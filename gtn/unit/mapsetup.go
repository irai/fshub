package unit

import (
	"fmt"
	"image"
	"sort"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Map Setup (guide 8.1.2.2, table 8-7) and Map Detail (8.1.4) ----
//
// Each kind of waypoint is drawn at map ranges up to its Map Setup range;
// heliports are off by default (guide: "Heliports (Optional) Off, On").
// Map Detail 0-3 removes more as it rises (guide table 8-18): level 1
// drops small airports, level 2 navaids, intersections, user waypoints and
// Class B/C/D airspace, level 3 everything but the flight plan. Labels are
// placed most important first and skipped where they would overlap.

// map feature classes with their own ranges
const (
	mfAirport = iota
	mfInt
	mfNDB
	mfVOR
	mfUser
	mfCount
)

var mfNames = [mfCount]string{"Airport", "Intersection", "NDB", "VOR", "User Wpt"}

// range choices per feature (guide table 8-7; 0 = Off)
var mfChoices = [mfCount][]float64{
	{0, 7.5, 10, 15, 25, 40, 50, 75, 100, 150},
	{0, 0.75, 1, 1.5, 2.5, 4, 5, 7.5, 10},
	{0, 0.75, 1, 1.5, 2.5, 4, 5, 7.5, 10},
	{0, 10, 15, 25, 40, 50, 75, 100},
	{0, 0.75, 1, 1.5, 2.5, 4, 5, 7.5, 10, 15, 25, 40, 50, 75, 100},
}

type mapSettings struct {
	rng       [mfCount]float64
	heliports bool
	detail    int // Map Detail 0 (most) .. 3 (least)

	// GTN Map Setup (gtn_map.go)
	northUpAbove float64    // NM; the map turns north up above this range, 0 Off
	noRing       bool       // NAV Range Ring off
	showBelow    int        // Show Airspaces: index into showAirspaceNames
	asRng        [6]float64 // airspace ranges: B/TMA/AWY, C/CTA, A/D, restricted, MOA, other
}

// defaultMapSettings are the trainer's Map Setup defaults (GTN 6.72).
func defaultMapSettings() mapSettings {
	return mapSettings{
		rng:          [mfCount]float64{25, 4, 5, 10, 5},
		heliports:    true,
		northUpAbove: 40,
		asRng:        [6]float64{150, 150, 150, 150, 40, 150},
	}
}

func featureOf(w *navdb.Waypoint) int {
	switch w.Kind {
	case navdb.Airport:
		return mfAirport
	case navdb.Intersection:
		return mfInt
	case navdb.NDB:
		return mfNDB
	case navdb.VOR:
		return mfVOR
	}
	return mfUser
}

// airportSize ranks airports: 3 large, 2 medium, 1 small or unknown, 0
// heliports and seaplane bases, -1 closed.
func airportSize(w *navdb.Waypoint) int {
	switch w.SubType {
	case "large_airport":
		return 3
	case "medium_airport":
		return 2
	case "heliport", "seaplane_base", "balloonport":
		return 0
	case "closed":
		return -1
	}
	return 1
}

// priority orders labels and symbols: the flight plan's waypoints first,
// then large airports, VORs, medium airports, small airports, NDBs,
// intersections, user waypoints.
func mapPriority(w *navdb.Waypoint, inPlan bool) int {
	if inPlan {
		return 100
	}
	switch w.Kind {
	case navdb.Airport:
		return []int{0, 30, 60, 90}[max(0, airportSize(w))]
	case navdb.VOR:
		return 70
	case navdb.NDB:
		return 25
	case navdb.Intersection:
		return 20
	}
	return 15
}

// shown reports whether w is drawn at map range ring.
func (u *Unit) shown(w *navdb.Waypoint, ring float64) bool {
	s := u.mapSet
	f := featureOf(w)
	if s.rng[f] == 0 || ring > s.rng[f] {
		return false
	}
	if s.detail >= 3 {
		return false
	}
	if f == mfAirport {
		size := airportSize(w)
		switch {
		case size < 0:
			return false
		case size == 0 && !s.heliports:
			return false
		case size <= 1 && s.detail >= 1:
			return false
		case size == 1 && ring > s.rng[f]/3:
			// small airports only at closer ranges (ours: a third of the
			// airport range), as the unit thins them out
			return false
		}
		return true
	}
	return s.detail < 2
}

// drawWaypoints draws the waypoints in view, most important first, with
// no two symbols on top of each other and no overlapping labels. It
// returns the numbers of symbols and labels drawn.
func (u *Unit) drawWaypoints(c *gfx.Canvas, v mapView, ring float64) (int, int) {
	rangeNM := float64(v.r.Dx()) / v.pxPerNM
	inPlan := map[*navdb.Waypoint]bool{}
	if fp := u.Nav.Plan(); fp != nil {
		for _, w := range fp.Waypoints {
			inPlan[w] = true
		}
	}
	if d := u.Nav.DirectTarget(); d != nil {
		inPlan[d] = true
	}
	type item struct {
		w   *navdb.Waypoint
		pt  image.Point
		pri int
	}
	var items []item
	for _, k := range []navdb.Kind{navdb.Airport, navdb.VOR, navdb.NDB, navdb.Intersection, navdb.User} {
		if u.mapSet.rng[featureOf(&navdb.Waypoint{Kind: k})] < ring && !anyInPlan(inPlan, k) {
			continue
		}
		for _, n := range u.DB.Nearest(v.pos, k, 600, rangeNM, nil) {
			w := n.W
			if !inPlan[w] && !u.shown(w, ring) {
				continue
			}
			pt := v.project(w.Pos)
			if !pt.In(v.r) {
				continue
			}
			items = append(items, item{w, pt, mapPriority(w, inPlan[w])})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].pri > items[j].pri })
	var symbols, labels []image.Rectangle
	u.mapDrawn = u.mapDrawn[:0]
	overlaps := func(r image.Rectangle, list []image.Rectangle) bool {
		for _, o := range list {
			if r.Overlaps(o) {
				return true
			}
		}
		return false
	}
	for _, it := range items {
		sym := image.Rect(it.pt.X-5, it.pt.Y-5, it.pt.X+5, it.pt.Y+5)
		if it.pri < 100 && overlaps(sym, symbols) {
			continue
		}
		symbols = append(symbols, sym)
		u.mapDrawn = append(u.mapDrawn, drawnWpt{w: it.w, pt: it.pt})
		drawWaypointSymbol(c, it.pt, it.w)
		lw := gfx.TextW(it.w.Ident, gfx.Label)
		lr := image.Rect(it.pt.X+8, it.pt.Y-14, it.pt.X+8+lw, it.pt.Y-14+gfx.LineH(gfx.Label))
		if it.pri < 100 && overlaps(lr, labels) {
			continue
		}
		labels = append(labels, lr)
		c.Text(lr.Min.X, lr.Min.Y, it.w.Ident, white, gfx.Label)
	}
	return len(symbols), len(labels)
}

func anyInPlan(in map[*navdb.Waypoint]bool, k navdb.Kind) bool {
	for w := range in {
		if w.Kind == k {
			return true
		}
	}
	return false
}

// ---- GNC Map Setup page ----

// gncMapSetupPage is the GNC 355's Map Setup: a grid of the waypoint
// ranges and Heliports. The GTN's tabbed Map Setup is in gtn_map.go.
type gncMapSetupPage struct{}

func (p *gncMapSetupPage) title() string        { return "Map Setup" }
func (p *gncMapSetupPage) keys(*Unit) frameKeys { return frameKeys{} }

func fmtFeatureRange(nm float64) string {
	if nm == 0 {
		return "Off"
	}
	return fmt.Sprintf("%g NM", nm)
}

// mapSetupKey is the key of feature f (0..4) or heliports (5).
func mapSetupKey(i int) image.Rectangle {
	col, row := i%3, i/3
	x, y := 76+col*136, 40+row*100
	return image.Rect(x, y, x+126, y+84)
}

func (p *gncMapSetupPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconMap, "Map Setup - Aviation")
	s := &u.mapSet
	for f := 0; f < mfCount; f++ {
		f := f
		cur := 0
		for i, v := range mfChoices[f] {
			if v == s.rng[f] {
				cur = i
			}
		}
		u.valueKey(c, mapSetupKey(f), mfNames[f]+" Range", fmtFeatureRange(s.rng[f]), "", true, func() {
			var names []string
			for _, v := range mfChoices[f] {
				names = append(names, fmtFeatureRange(v))
			}
			u.push(&listPage{heading: mfNames[f] + " Range", sel: cur, top: max(0, cur-1), items: rangeItems(names, func(i int) {
				s.rng[f] = mfChoices[f][i]
			})})
		})
	}
	u.toggleKey(c, mapSetupKey(5), "Heliports", s.heliports, true, func() { s.heliports = !s.heliports })
}

func rangeItems(names []string, set func(int)) []listItem {
	out := make([]listItem, len(names))
	for i, n := range names {
		i := i
		out[i] = listItem{text: n, fn: func() { set(i) }}
	}
	return out
}
