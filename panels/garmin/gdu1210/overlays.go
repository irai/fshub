package gdu1210

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Map overlays: airspace boundaries and runways (PG section 5, map
// setup). Airspace comes from the user's OpenAir file (navbus.Env); the
// unit's own database also has obstacles and airways, which fshub's open
// data does not, so those are not drawn.

// Ranges, NM, up to which each overlay shows.
const (
	airspaceMaxNM = 40
	runwayMaxNM   = 10
)

var (
	asBlue    = color.RGBA{0x40, 0x90, 0xff, 0xff}
	asMagenta = color.RGBA{0xd0, 0x40, 0xd0, 0xff}
	runwayCol = color.RGBA{0xd8, 0xd8, 0xd8, 0xff}
)

// airspaceStyle is the colour and dash of a class: Class B and TMA solid
// blue, Class C and CTA solid magenta, Class D and CTR dashed blue,
// restricted, prohibited and danger areas dotted blue, MOAs dotted
// magenta (the usual chart conventions the unit follows). Other classes
// are not drawn.
func airspaceStyle(c airspace.Class) (col color.Color, dash float64, ok bool) {
	switch c {
	case airspace.ClassB, airspace.ClassTMA:
		return asBlue, 0, true
	case airspace.ClassC, airspace.ClassCTA:
		return asMagenta, 0, true
	case airspace.ClassD, airspace.ClassCTR, airspace.ClassA:
		return asBlue, 10, true
	case airspace.ClassRestricted, airspace.ClassProhibited, airspace.ClassDanger:
		return asBlue, 4, true
	case airspace.ClassMOA:
		return asMagenta, 4, true
	}
	return nil, 0, false
}

// airspace draws the boundaries near the map.
func (v mapView) airspace(set *airspace.Set, rangeNM float64) {
	if set == nil || rangeNM > airspaceMaxNM {
		return
	}
	for _, a := range set.InBox(v.here, rangeNM*1.5) {
		col, dash, ok := airspaceStyle(a.Class)
		if !ok || len(a.Points) < 2 {
			continue
		}
		n := len(a.Points)
		px, py := v.xy(a.Points[n-1])
		for _, p := range a.Points {
			x, y := v.xy(p)
			v.dashed(px, py, x, y, dash, col)
			px, py = x, y
		}
	}
}

// dashed draws a segment with dashes of length dash pixels (0: solid).
func (v mapView) dashed(x0, y0, x1, y1, dash float64, col color.Color) {
	if dash <= 0 {
		v.line(x0, y0, x1, y1, 2, col)
		return
	}
	l := math.Hypot(x1-x0, y1-y0)
	if l > 4000 { // far off the map
		return
	}
	for s := 0.0; s < l; s += 2 * dash {
		e := math.Min(l, s+dash)
		v.line(x0+(x1-x0)*s/l, y0+(y1-y0)*s/l, x0+(x1-x0)*e/l, y0+(y1-y0)*e/l, 2, col)
	}
}

// runwayHeading is the magnetic heading of a runway's first end from its
// name ("16R/34L" -> 160), or false.
func runwayHeading(name string) (float64, bool) {
	end, _, _ := strings.Cut(name, "/")
	end = strings.TrimRight(end, "LRCW ")
	n, err := strconv.Atoi(end)
	if err != nil || n < 1 || n > 36 {
		return 0, false
	}
	return float64(n * 10), true
}

// runways draws the airports' runways at short ranges. The database has
// each runway's name and length but not its ends, so a runway is drawn
// through the airport's reference point along the heading its name gives:
// close for a single runway, approximate for parallel and crossing ones.
func (v mapView) runways(db *navdb.DB, rangeNM float64) {
	if db == nil || rangeNM > runwayMaxNM {
		return
	}
	for _, w := range db.InBox(v.here, rangeNM*1.5) {
		if w.Kind != navdb.Airport {
			continue
		}
		mv := w.MagVar
		if math.IsNaN(mv) {
			mv = 0
		}
		for _, r := range w.Runways {
			hdg, ok := runwayHeading(r.Name)
			if !ok || r.LengthFt <= 0 {
				continue
			}
			half := float64(r.LengthFt) / 2 / 6076.12 // NM
			a := geo.Destination(w.Pos, hdg+mv+180, half)
			b := geo.Destination(w.Pos, hdg+mv, half)
			x0, y0 := v.xy(a)
			x1, y1 := v.xy(b)
			wpx := int(math.Max(3, math.Min(10, float64(max(r.WidthFt, 75))/6076.12*v.pxPerNM)))
			v.line(x0, y0, x1, y1, wpx, runwayCol)
		}
	}
}
