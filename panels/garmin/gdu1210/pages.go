package gdu1210

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
)

// More MFD pages: CHRT and SXM (PG section 5), and lean assist on the
// engine page (PG section 9).

const (
	pageChrt = "CHRT"
	pageSxm  = "SXM"
)

// The CHRT page. The real unit shows charts from its chart database
// (ChartView or FliteCharts), which fshub may not use (clean-room rules).
// It shows an airport page instead: the destination or the nearest
// airport, a diagram of its runways and its frequencies. The database has
// each runway's name and length but not its ends, so every runway is drawn
// through the airport's reference point: a sketch, not a chart.

// chartAirport is the airport the CHRT page shows: the flight plan's last
// waypoint when it is an airport, else the nearest airport.
func chartAirport(st state) *navdb.Waypoint {
	if st.db == nil {
		return nil
	}
	here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
	if st.hasPlan && len(st.plan.Waypoints) > 0 {
		last := st.plan.Waypoints[len(st.plan.Waypoints)-1]
		p := geo.LatLon{Lat: last.Lat, Lon: last.Lon}
		for _, w := range st.db.Find(last.Ident, p) {
			if w.Kind == navdb.Airport && geo.Distance(w.Pos, p) < 2 {
				return w
			}
		}
	}
	if !st.gpsOK {
		return nil
	}
	if n := st.db.Nearest(here, navdb.Airport, 1, 100, nil); len(n) > 0 {
		return n[0].W
	}
	return nil
}

func drawChartPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	w := chartAirport(st)
	if w == nil {
		c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2, "NO AIRPORT", efis.White, efis.Mid)
		return
	}
	title := w.Ident
	if w.Name != "" {
		title += "  " + strings.ToUpper(w.Name)
	}
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+8, title, efis.Cyan, efis.Mid)
	info := "ELEV " + strconv.Itoa(int(math.Round(w.ElevFt))) + "FT"
	if st.gpsOK {
		here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
		brg := geo.Bearing(here, w.Pos)
		if st.simOK {
			brg -= float64(st.sim.MagVar)
		}
		info += "   " + efis.Deg3(brg) + "  " + strconv.FormatFloat(geo.Distance(here, w.Pos), 'f', 1, 64) + "NM"
	}
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+40, info, efis.White, efis.Body)

	// diagram: north up, the longest runway fills about half the width
	dia := image.Rect(b.Min.X+20, b.Min.Y+70, b.Max.X-20, b.Min.Y+470)
	c.Fill(dia, color.RGBA{0x12, 0x18, 0x14, 0xff})
	c.Rect(dia, efis.DarkGrey)
	longest := 0
	for _, r := range w.Runways {
		longest = max(longest, r.LengthFt)
	}
	cx, cy := float64(dia.Min.X+dia.Dx()/2), float64(dia.Min.Y+dia.Dy()/2)
	mv := w.MagVar
	if math.IsNaN(mv) {
		mv = 0
	}
	if longest > 0 {
		pxPerFt := float64(dia.Dy()) * 0.8 / float64(longest)
		for _, r := range w.Runways {
			hdg, ok := efis.RunwayHeading(r.Name)
			if !ok || r.LengthFt <= 0 {
				continue
			}
			t := hdg + mv
			half := float64(r.LengthFt) / 2 * pxPerFt
			x0, y0 := efis.Polar(cx, cy, half, t+180)
			x1, y1 := efis.Polar(cx, cy, half, t)
			wid := int(math.Max(4, float64(max(r.WidthFt, 75))*pxPerFt))
			col := efis.RunwayCol
			if !r.Hard {
				col = color.RGBA{0x8a, 0x7a, 0x5a, 0xff}
			}
			c.ThickLine(int(x0), int(y0), int(x1), int(y1), wid, col)
			ends := strings.SplitN(r.Name, "/", 2)
			lx, ly := efis.Polar(cx, cy, half+16, t+180)
			c.TextC(int(lx), int(ly)-gfx.LineH(efis.Small)/2, ends[0], efis.White, efis.Small)
			if len(ends) == 2 {
				lx, ly = efis.Polar(cx, cy, half+16, t)
				c.TextC(int(lx), int(ly)-gfx.LineH(efis.Small)/2, ends[1], efis.White, efis.Small)
			}
		}
	}
	efis.Tri(c, float64(dia.Max.X-20), float64(dia.Min.Y+10), float64(dia.Max.X-26), float64(dia.Min.Y+24), float64(dia.Max.X-14), float64(dia.Min.Y+24), efis.White)
	c.TextC(dia.Max.X-20, dia.Min.Y+26, "N", efis.White, efis.Small)
	c.Text(dia.Min.X+6, dia.Max.Y-gfx.LineH(efis.Small)-4, "Sketch from runway data: not a chart", efis.Grey, efis.Small)

	// runways and frequencies
	y := dia.Max.Y + 10
	rw := append([]navdb.Runway(nil), w.Runways...)
	sort.Slice(rw, func(i, j int) bool { return rw[i].LengthFt > rw[j].LengthFt })
	for _, r := range rw {
		if y > b.Max.Y-130 {
			break
		}
		s := r.Name + "  " + strconv.Itoa(r.LengthFt) + " x " + strconv.Itoa(r.WidthFt) + "FT"
		if r.Surface != "" {
			s += "  " + strings.ToUpper(r.Surface)
		}
		c.Text(b.Min.X+24, y, s, efis.White, efis.Body)
		y += gfx.LineH(efis.Body) + 2
	}
	y += 6
	for _, f := range w.Freqs {
		if y > b.Max.Y-gfx.LineH(efis.Body)-4 {
			break
		}
		c.Text(b.Min.X+24, y, f.Type, efis.Cyan, efis.Body)
		c.TextR(b.Max.X-24, y, strconv.FormatFloat(f.MHz, 'f', 3, 64), efis.White, efis.Body)
		y += gfx.LineH(efis.Body) + 2
	}
}

// drawSXMPage is the SiriusXM page. Its weather and audio come from a
// GDL 69 receiver, which no simulator has, so the page says so.
func drawSXMPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+8, "SiriusXM", efis.White, efis.Mid)
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2-gfx.LineH(efis.Mid), "NO SXM RECEIVER", efis.Yellow, efis.Mid)
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2+8, "Datalink weather and audio need a GDL 69", efis.Grey, efis.Body)
}

// Lean assist (PG section 9): with it on, the engine page remembers the
// peak EGT while the pilot leans and shows how far below the peak the
// EGT now is.

// leanState follows the peak EGT.
type leanState struct {
	peak   float64
	peaked bool // EGT has come down from the peak
}

// leanPeakDropF is how far below the peak the EGT must fall before the
// peak counts as found.
const leanPeakDropF = 5

func (l *leanState) update(egt float64) {
	if math.IsNaN(egt) {
		return
	}
	if egt > l.peak {
		l.peak, l.peaked = egt, false
	} else if l.peak-egt >= leanPeakDropF {
		l.peaked = true
	}
}

// leanKey is the engine page's Lean Assist key (MFD pane coordinates).
var leanKey = image.Rect(mfdRect.Max.X-180, 642, mfdRect.Max.X-10, 690)

// drawLeanAssist draws the key and, when on, the peak and the difference.
func drawLeanAssist(c *gfx.Canvas, st state) {
	k := leanKey
	bg := color.RGBA{0x2c, 0x30, 0x36, 0xff}
	c.FillRound(k, 6, bg)
	col := color.Color(efis.White)
	if st.leanOn {
		c.RoundRect(k, 6, 2, efis.Cyan)
		col = efis.Cyan
	}
	c.TextC(k.Min.X+k.Dx()/2, k.Min.Y+(k.Dy()-gfx.LineH(efis.Body))/2, "Lean Assist", col, efis.Body)
	if !st.leanOn {
		return
	}
	x := k.Min.X - 190 // left of the key
	if st.lean.peak <= 0 {
		c.Text(x, k.Min.Y+4, "Lean to find the peak EGT", efis.White, efis.Body)
		return
	}
	c.Text(x, k.Min.Y-2, "PEAK "+strconv.Itoa(int(math.Round(st.lean.peak)))+"°F", efis.Cyan, efis.Body)
	if st.lean.peaked && st.engOK {
		d := st.eng[0].EGTF - st.lean.peak
		c.Text(x, k.Min.Y+22, "ΔPEAK "+strconv.Itoa(int(math.Round(d)))+"°F", efis.Cyan, efis.Body)
	}
	if st.leanTxt != "" {
		// a lean assist alert: the delta, black on white, for 5 s (PG 9-39)
		w := gfx.TextW(st.leanTxt, efis.Body) + 12
		r := image.Rect(x, k.Min.Y-34, x+w, k.Min.Y-34+gfx.LineH(efis.Body)+4)
		c.Fill(r, efis.White)
		c.Text(r.Min.X+6, r.Min.Y+2, st.leanTxt, efis.Black, efis.Body)
	}
}
