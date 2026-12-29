package efis

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain/relief"
)

// Synthetic vision, shared by the Garmin flight displays (the TXi's PFD
// and the G1000's): the ground on the attitude display is drawn from
// terrain heights instead of a flat brown, through the shared terrain
// renderer (gns/terrain/relief.View). Hills nearer the aircraft hide the
// ground behind them, high ground stands up above the horizon, slopes are
// lit, and the terrain fades with distance. Runways, airport signs,
// horizon headings, pathways and the flight path marker are drawn over
// it. Without terrain data, a position or air data, the plain ground
// stays.

// SVT tuning.
const (
	svtFarNM  = 25.0 // farthest terrain drawn
	svtNearNM = 0.02 // first sample
	svtSteps  = 180  // distance samples a column, spaced geometrically
	// svtTolNM is how far a sample may be from its exact position: the
	// columns use a flat chart around the aircraft (geo.Local), as exact
	// positions cost most of a frame
	svtTolNM = 0.1
)

// svtGround is the colour of land by height: the muted green the trainer
// shows on low ground, then the maps' colours (topo): tan hills, brown
// mountains, grey rock and pale summits.
var svtGround = relief.Ramp([]relief.Stop{
	{Ft: 0, Col: color.RGBA{0x3d, 0x73, 0x4f, 0xff}},
	{Ft: 700, Col: color.RGBA{0x52, 0x7e, 0x46, 0xff}},
	{Ft: 2000, Col: color.RGBA{0x84, 0x8c, 0x4a, 0xff}},
	{Ft: 4000, Col: color.RGBA{0xae, 0x96, 0x56, 0xff}},
	{Ft: 7000, Col: color.RGBA{0xa4, 0x7c, 0x50, 0xff}},
	{Ft: 10000, Col: color.RGBA{0x96, 0x86, 0x78, 0xff}},
	{Ft: 14000, Col: color.RGBA{0xb0, 0xae, 0xac, 0xff}}, // the pitch scale is white
})

var (
	svtWater = color.RGBA{0x06, 0x12, 0x8c, 0xff}
	svtHaze  = color.RGBA{0x86, 0xa0, 0xc4, 0xff} // distance fade, toward the sky's colour
)

// SVT is one frame of synthetic vision: where the aircraft is, its
// attitude, and the attitude display's geometry. A zero Terrain or an
// invalid position draws nothing.
type SVT struct {
	OK          bool // position, air data and attitude are valid
	Here        geo.LatLon
	AltFt       float64 // GPS altitude: the terrain and runways are drawn at true heights
	HeadingTrue float64
	Pitch, Roll float64
	CX, CY      float64 // where the horizon crosses the aircraft symbol at zero pitch
	PxPerDeg    float64
	Focal       float64 // relief.View's: a camera's picture, for an outside view; 0 for a display
	Terrain     func(geo.LatLon) (float64, bool)
	Cache       *relief.Cache // the terrain kept between frames, or nil
	// DimRunways greys the runways more than 45° off the heading (the
	// G1000's synthetic vision)
	DimRunways bool
	// Haze is the colour distant terrain fades to; zero for the flight
	// displays' own, which goes with their deep blue sky.
	Haze color.RGBA
}

// DrawTerrain shades the ground from terrain heights. It reports whether it
// drew anything.
func (s SVT) DrawTerrain(c *gfx.Canvas) bool {
	if !s.OK || s.Terrain == nil {
		return false
	}
	haze := s.Haze
	if haze.A == 0 {
		haze = svtHaze
	}
	v := relief.View{
		Here: s.Here, AltFt: s.AltFt, Heading: s.HeadingTrue, Pitch: s.Pitch, Roll: s.Roll,
		CX: s.CX, CY: s.CY, PxPerDeg: s.PxPerDeg, Focal: s.Focal,
		FarNM: svtFarNM, NearNM: svtNearNM, Steps: svtSteps, ShadeTolNM: svtTolNM,
		Ground: svtGround, Water: svtWater, Haze: haze, HazeMax: 0.6, Exaggeration: 5,
		Cache: s.Cache,
	}
	return v.Draw(c, s.Terrain)
}

// Point is the screen point of a direction az degrees right of the
// heading and el degrees above the horizon, with the display's pitch and
// roll.
func (s SVT) Point(az, el float64) (float64, float64) {
	sin, cos := math.Sincos(s.Roll * math.Pi / 180)
	u, o := az*s.PxPerDeg, (s.Pitch-el)*s.PxPerDeg
	if s.Focal > 0 {
		const rad = math.Pi / 180
		u = math.Tan(az*rad) * s.Focal
		o = (math.Tan(s.Pitch*rad) - math.Tan(el*rad)/math.Cos(az*rad)) * s.Focal
	}
	return s.CX + o*sin + u*cos, s.CY + o*cos - u*sin
}

// Look is the direction of p at altFt from the aircraft: degrees right of
// the heading, degrees above the horizon, and the distance in nm.
func (s SVT) Look(p geo.LatLon, altFt float64) (az, el, nm float64) {
	nm = geo.Distance(s.Here, p)
	az = geo.Norm180(geo.Bearing(s.Here, p) - s.HeadingTrue)
	el = math.Atan((altFt-s.AltFt)/(math.Max(nm, 0.001)*6076.12)) * 180 / math.Pi
	return az, el, nm
}

// SVTRunwayNM is how far away SVT draws runways.
const SVTRunwayNM = 10.0

var (
	svtRunwayCol = color.RGBA{0xb4, 0xb4, 0xb8, 0xff} // within 45° of the heading
	svtRunwayDim = color.RGBA{0x80, 0x80, 0x84, 0xff} // the others
)

// Runways draws the runways near the aircraft on the synthetic terrain
// (G1000 PG 8, Runways): within 45° of the heading in white, the others
// grey; the runway of the active approach is outlined in white. They come
// from StripsNear, and lie on the ground Terrain gives, which Level has made
// flat under them.
func (s SVT) Runways(c *gfx.Canvas, rwys []Strip, apprAirport, apprRunway string) {
	if !s.OK || s.Terrain == nil {
		return
	}
	for _, r := range rwys {
		// up the left edge and back down the right one, in pieces: the part
		// beside and behind the aircraft is left out, and in a picture drawn
		// by angles a long edge is a curve
		e := r.Ends[0]
		var left, right [][2]float64
		n := max(2, int(math.Ceil(r.LongFt/500)))
		for i := 0; i <= n; i++ {
			ft := r.LongFt * float64(i) / float64(n)
			a, okA := s.groundPoint(e.At(ft, -r.HalfFt))
			b, okB := s.groundPoint(e.At(ft, r.HalfFt))
			if okA && okB {
				left, right = append(left, a), append(right, b)
			} else if len(left) > 0 {
				break // the rest is behind
			}
		}
		if len(left) < 2 {
			continue
		}
		slices.Reverse(right)
		poly := append(left, right...)
		col := svtRunwayDim
		if d := math.Abs(geo.Norm180(e.Course - s.HeadingTrue)); !s.DimRunways || d <= 45 || d >= 135 {
			col = svtRunwayCol
		}
		c.FillPoly(poly, col)
		if r.Airport == apprAirport && runwayMatch(r.Ends[0].Name+"/"+r.Ends[1].Name, apprRunway) {
			Outline(c, poly, 2, White)
		}
	}
}

// groundPoint is the screen point of p on the ground. ok is false where there
// is no terrain, and too near or too far to the side to draw.
func (s SVT) groundPoint(p geo.LatLon) (at [2]float64, ok bool) {
	ft, ok := s.Terrain(p)
	if !ok {
		return at, false
	}
	az, el, nm := s.Look(p, ft)
	if nm < 0.02 || math.Abs(az) > 80 {
		return at, false
	}
	x, y := s.Point(az, el)
	return [2]float64{x, y}, true
}

// runwayMatch reports whether a runway named "11C/29C" includes the end
// an approach names ("11C", "RW11C").
func runwayMatch(name, end string) bool {
	if end == "" {
		return false
	}
	if len(end) > 2 && end[:2] == "RW" {
		end = end[2:]
	}
	for i := 0; i <= len(name)-len(end); i++ {
		if name[i:i+len(end)] == end && (i+len(end) == len(name) || name[i+len(end)] == '/') && (i == 0 || name[i-1] == '/') {
			return true
		}
	}
	return false
}

// FPM draws the flight path marker (G1000 PG 8, Flight Path Marker; TXi
// PG 4-13): a green circle with wings where the aircraft is going, offset
// from the aircraft symbol by the drift (track against heading) and by
// the flight path angle against the pitch. It needs a ground speed above
// 30 kt.
func (s SVT) FPM(c *gfx.Canvas, trackTrue, gsKt, vsFPM float64) {
	if !s.OK || gsKt < 30 {
		return
	}
	az := geo.Norm180(trackTrue - s.HeadingTrue)
	el := math.Atan(vsFPM/(gsKt*101.27)) * 180 / math.Pi
	x, y := s.Point(az, el)
	xi, yi := int(math.Round(x)), int(math.Round(y))
	c.Ring(xi, yi, 9, 3, Green)
	c.ThickLine(xi-22, yi, xi-9, yi, 3, Green)
	c.ThickLine(xi+9, yi, xi+22, yi, 3, Green)
	c.ThickLine(xi, yi-9, xi, yi-17, 3, Green)
}

// HorizonHeadings draws heading marks and digits on the zero pitch line
// (G1000 PG 8, Horizon Heading): every 30°, about 60° either side, the
// digits in tens of degrees as on the HSI. hdgMag is the magnetic
// heading the marks are labelled with.
func (s SVT) HorizonHeadings(c *gfx.Canvas, hdgMag float64) {
	if !s.OK {
		return
	}
	first := math.Ceil((hdgMag-60)/30) * 30
	for h := first; h <= hdgMag+60; h += 30 {
		x, y := s.Point(h-hdgMag, 0) // on the zero pitch line
		xi, yi := int(math.Round(x)), int(math.Round(y))
		c.ThickLine(xi, yi, xi, yi-10, 2, White)
		n := int(geo.Norm360(h)/10) % 36
		if n == 0 {
			n = 36
		}
		label := strconv.Itoa(n)
		switch n {
		case 36:
			label = "N"
		case 9:
			label = "E"
		case 18:
			label = "S"
		case 27:
			label = "W"
		}
		c.TextC(xi, yi-12-gfx.LineH(Small), label, White, Small)
	}
}

// Airport sign distances (G1000 PG 8, Airport Signs): a sign shows from
// 15 nm, with its identifier inside 8 nm, and goes at 4.5 nm.
const (
	signFarNM   = 15.0
	signIdentNM = 8.0
	signNearNM  = 4.5
)

// AirportSigns draws a signpost over each airport between 15 and 4.5 nm
// ahead, with the identifier inside 8 nm.
func (s SVT) AirportSigns(c *gfx.Canvas, db *navdb.DB) {
	if !s.OK || db == nil {
		return
	}
	for _, w := range db.InBox(s.Here, signFarNM) {
		if w.Kind != navdb.Airport {
			continue
		}
		az, el, nm := s.Look(w.Pos, w.ElevFt)
		if nm > signFarNM || nm < signNearNM || math.Abs(az) > 60 {
			continue
		}
		x, y := s.Point(az, el)
		xi, yi := int(math.Round(x)), int(math.Round(y))
		c.ThickLine(xi, yi, xi, yi-34, 2, White)
		if nm <= signIdentNM {
			tw := gfx.TextW(w.Ident, Small) + 8
			c.Fill(image.Rect(xi-tw/2, yi-54, xi+tw/2, yi-34), White)
			c.TextC(xi, yi-52, w.Ident, Black, Small)
		} else {
			c.Fill(image.Rect(xi-8, yi-48, xi+8, yi-34), White)
		}
	}
}

// PathwayBox is one pathway box: its centre and the altitude it is at.
type PathwayBox struct {
	Pos   geo.LatLon
	AltFt float64
}

// Pathway draws pathway boxes (G1000 PG 8, Pathways): rectangles 700 ft
// wide and 200 ft tall along the route, nearest last so they overlap the
// far ones, in col (magenta for GPS, green for a localizer). trackTrue is
// the direction of the route at each box.
func (s SVT) Pathway(c *gfx.Canvas, boxes []PathwayBox, trackTrue []float64, col color.Color) {
	if !s.OK {
		return
	}
	const halfW, halfH = 350.0 / 6076.12, 100.0
	for i := len(boxes) - 1; i >= 0; i-- {
		b := boxes[i]
		var pts [][2]float64
		ok := true
		for _, k := range [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			p := geo.Destination(b.Pos, trackTrue[i]+90, k[0]*halfW)
			az, el, nm := s.Look(p, b.AltFt+k[1]*halfH)
			if nm < 0.15 || math.Abs(az) > 70 {
				ok = false
				break
			}
			x, y := s.Point(az, el)
			pts = append(pts, [2]float64{x, y})
		}
		if ok {
			Outline(c, pts, 2, col)
		}
	}
}
