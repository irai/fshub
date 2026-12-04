package unit

import (
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// icon is a key or tile pictogram. These are simple geometric glyphs drawn
// here, not Garmin artwork (clean-room rules, gtn/README.md).
type icon int

const (
	iconNone icon = iota
	iconMenu
	iconMsg
	iconBack
	iconCancel
	iconFind
	iconRemove
	iconZoomIn
	iconZoomOut
	iconUp
	iconDown
	iconDirect
	iconMap
	iconTraffic
	iconTerrain
	iconWeather
	iconDNav
	iconFPL
	iconProc
	iconNearest
	iconWptInfo
	iconServices
	iconUtilities
	iconSystem
	iconAirport
	iconInt
	iconVOR
	iconNDB
	iconUser
	iconAirspace
	iconHome
	iconRunway
	iconFreq
	iconNotam
	iconVNAV
	iconTrip
	iconFuel
	iconDALT
	iconRAIM
	iconTimer
	iconSched
	iconChecklist
	iconLogs
	iconClean
	iconCatalog // FPL Menu: a notepad of waypoints
	iconPreview // FPL Menu: an aircraft beside a waypoint list
	iconPTK     // Parallel Track: an aircraft on a track offset from the course
)

var (
	icCyan   = color.RGBA{40, 200, 240, 255}
	icBlue   = color.RGBA{30, 110, 220, 255}
	icOrange = color.RGBA{240, 140, 20, 255}
	icBrown  = color.RGBA{150, 90, 40, 255}
	icRed    = color.RGBA{220, 40, 30, 255}
	icGrey   = color.RGBA{190, 196, 204, 255}
	icGreen  = color.RGBA{90, 190, 60, 255}
)

// drawIcon draws ic centred in r.
func drawIcon(c *gfx.Canvas, ic icon, r image.Rectangle, disabled bool) {
	cx, cy := float64(r.Min.X)+float64(r.Dx())/2, float64(r.Min.Y)+float64(r.Dy())/2
	s := math.Min(float64(r.Dx()), float64(r.Dy())) / 2 // half size
	pick := func(col color.RGBA) color.RGBA {
		if disabled {
			return dim
		}
		return col
	}
	ix, iy := int(cx), int(cy)
	poly := func(col color.RGBA, pts ...[2]float64) {
		q := make([][2]float64, len(pts))
		for i, p := range pts {
			q[i] = [2]float64{cx + p[0]*s, cy + p[1]*s}
		}
		c.FillPoly(q, pick(col))
	}
	line := func(col color.RGBA, w int, x0, y0, x1, y1 float64) {
		c.ThickLine(int(cx+x0*s), int(cy+y0*s), int(cx+x1*s), int(cy+y1*s), w, pick(col))
	}
	rad := func(f float64) int { return int(math.Round(f * s)) }

	switch ic {
	case iconMenu:
		for i := -1; i <= 1; i++ {
			y := cy + float64(i)*0.45*s
			c.FillRound(image.Rect(int(cx-0.8*s), int(y-0.14*s), int(cx+0.8*s), int(y+0.14*s)), 1, pick(icCyan))
		}
	case iconMsg:
		er := image.Rect(int(cx-0.8*s), int(cy-0.55*s), int(cx+0.8*s), int(cy+0.55*s))
		c.FillRound(er, 2, pick(icCyan))
		line(color.RGBA{10, 40, 60, 255}, 2, -0.75, -0.5, 0, 0.1)
		line(color.RGBA{10, 40, 60, 255}, 2, 0.75, -0.5, 0, 0.1)
	case iconBack:
		poly(icCyan, [2]float64{-0.9, 0}, [2]float64{-0.2, -0.6}, [2]float64{-0.2, -0.22}, [2]float64{0.8, -0.22},
			[2]float64{0.8, 0.22}, [2]float64{-0.2, 0.22}, [2]float64{-0.2, 0.6})
	case iconCancel:
		line(icCyan, 3, -0.6, -0.6, 0.6, 0.6)
		line(icCyan, 3, -0.6, 0.6, 0.6, -0.6)
	case iconFind, iconZoomIn, iconZoomOut:
		c.Ring(int(cx-0.15*s), int(cy-0.15*s), rad(0.5), 2, pick(icGrey))
		line(icGrey, 3, 0.2, 0.2, 0.75, 0.75)
		if ic == iconZoomIn || ic == iconZoomOut {
			line(icCyan, 2, -0.4, -0.15, 0.1, -0.15)
			if ic == iconZoomIn {
				line(icCyan, 2, -0.15, -0.4, -0.15, 0.1)
			}
		}
	case iconRemove:
		c.Ring(ix, iy, rad(0.6), 2, pick(icGrey))
		line(icGrey, 2, -0.42, 0.42, 0.42, -0.42)
	case iconUp:
		poly(icCyan, [2]float64{0, -0.8}, [2]float64{0.7, 0.6}, [2]float64{-0.7, 0.6})
	case iconDown:
		poly(icCyan, [2]float64{0, 0.8}, [2]float64{0.7, -0.6}, [2]float64{-0.7, -0.6})
	case iconDirect:
		drawDirectSymbol(c, ix, iy, rad(0.9), pick(icGrey))
	case iconMap, iconHome:
		c.Disc(ix, iy, rad(0.75), pick(icBlue))
		poly(icGreen, [2]float64{-0.55, -0.4}, [2]float64{-0.1, -0.6}, [2]float64{0.05, -0.15}, [2]float64{-0.35, 0.2})
		poly(icGreen, [2]float64{0.15, 0.0}, [2]float64{0.6, -0.2}, [2]float64{0.55, 0.35}, [2]float64{0.2, 0.55})
		c.Ring(ix, iy, rad(0.75), 1, pick(icCyan))
	case iconTraffic:
		poly(white, [2]float64{-0.45, -0.75}, [2]float64{-0.1, -0.4}, [2]float64{-0.45, -0.05}, [2]float64{-0.8, -0.4})
		line(white, 2, 0.15, -0.3, 0.15, -0.8)
		poly(white, [2]float64{0.15, -0.9}, [2]float64{0.3, -0.65}, [2]float64{0, -0.65})
		c.Ring(int(cx+0.45*s), int(cy+0.45*s), rad(0.3), 2, pick(white))
	case iconTerrain:
		poly(icBrown, [2]float64{-0.9, 0.6}, [2]float64{-0.2, -0.6}, [2]float64{0.4, 0.6})
		poly(icRed, [2]float64{-0.1, 0.6}, [2]float64{0.4, -0.3}, [2]float64{0.9, 0.6})
		poly(yellow, [2]float64{-0.45, 0.6}, [2]float64{-0.2, 0.15}, [2]float64{0.05, 0.6})
	case iconWeather:
		c.Disc(int(cx-0.3*s), int(cy-0.1*s), rad(0.35), pick(icGrey))
		c.Disc(int(cx+0.15*s), int(cy-0.3*s), rad(0.42), pick(icGrey))
		c.Disc(int(cx+0.5*s), int(cy-0.05*s), rad(0.3), pick(icGrey))
		poly(yellow, [2]float64{0.1, 0.1}, [2]float64{0.35, 0.1}, [2]float64{0.2, 0.4}, [2]float64{0.4, 0.4},
			[2]float64{0.0, 0.95}, [2]float64{0.1, 0.5}, [2]float64{-0.05, 0.5})
	case iconDNav:
		c.Disc(ix, iy, rad(0.75), pick(icGrey))
		c.Disc(ix, iy, rad(0.6), pick(color.RGBA{245, 245, 250, 255}))
		poly(icRed, [2]float64{0.35, -0.35}, [2]float64{0.06, 0.06}, [2]float64{-0.06, -0.06})
		poly(icBlue, [2]float64{-0.35, 0.35}, [2]float64{0.06, 0.06}, [2]float64{-0.06, -0.06})
	case iconFPL:
		line(magenta, 2, -0.8, 0.6, -0.1, 0.1)
		line(icCyan, 2, -0.1, 0.1, 0.4, -0.4)
		line(icCyan, 2, 0.4, -0.4, 0.75, 0.3)
		c.Disc(int(cx+0.75*s), int(cy+0.3*s), 2, pick(icCyan))
		drawPlane(c, int(cx-0.35*s), int(cy-0.35*s), rad(0.35), -30, pick(white))
	case iconProc:
		c.RoundRect(image.Rect(int(cx-0.2*s), int(cy-0.25*s), int(cx+0.9*s), int(cy+0.25*s)), rad(0.25), 2, pick(icGrey))
		line(magenta, 2, -0.9, 0.8, -0.2, 0.25)
		drawPlane(c, int(cx-0.4*s), int(cy-0.45*s), rad(0.35), -30, pick(white))
	case iconNearest:
		line(magenta, 2, -0.5, 0.2, 0.4, -0.15)
		c.Disc(int(cx-0.5*s), int(cy+0.2*s), rad(0.25), pick(magenta))
		drawPlane(c, int(cx+0.45*s), int(cy-0.2*s), rad(0.4), 70, pick(white))
	case iconWptInfo:
		c.Disc(int(cx-0.45*s), int(cy+0.3*s), rad(0.3), pick(magenta))
		c.Disc(int(cx), int(cy-0.35*s), rad(0.3), pick(magenta))
		c.Ring(int(cx+0.45*s), int(cy+0.15*s), rad(0.25), 2, pick(icCyan))
	case iconServices:
		c.FillRound(image.Rect(int(cx-0.6*s), int(cy-0.45*s), int(cx+0.6*s), int(cy+0.35*s)), rad(0.3), pick(icBlue))
		poly(icBlue, [2]float64{-0.3, 0.3}, [2]float64{-0.45, 0.75}, [2]float64{0.05, 0.3})
		for i := -1; i <= 1; i++ {
			line(white, 1, -0.35, float64(i)*0.2-0.05, 0.35, float64(i)*0.2-0.05)
		}
	case iconUtilities:
		c.FillRound(image.Rect(int(cx-0.8*s), int(cy-0.25*s), int(cx+0.8*s), int(cy+0.6*s)), 2, pick(icBrown))
		c.RoundRect(image.Rect(int(cx-0.3*s), int(cy-0.55*s), int(cx+0.3*s), int(cy-0.2*s)), 2, 2, pick(icGrey))
		line(color.RGBA{90, 50, 20, 255}, 1, -0.8, 0.05, 0.8, 0.05)
	case iconSystem:
		drawGear(c, cx-0.3*s, cy-0.1*s, 0.42*s, pick(icGrey))
		c.FillRound(image.Rect(int(cx+0.2*s), int(cy-0.05*s), int(cx+0.9*s), int(cy+0.5*s)), 1, pick(icGrey))
	case iconAirport:
		c.Disc(ix, iy, rad(0.6), pick(magenta))
		line(white, 2, -0.35, 0.2, 0.35, -0.2)
		line(magenta, 3, 0, -0.9, 0, -0.55)
		line(magenta, 3, 0, 0.9, 0, 0.55)
		line(magenta, 3, -0.9, 0, -0.55, 0)
		line(magenta, 3, 0.9, 0, 0.55, 0)
	case iconInt:
		poly(icCyan, [2]float64{0, -0.75}, [2]float64{0.75, 0.6}, [2]float64{-0.75, 0.6})
	case iconVOR:
		hex := make([][2]float64, 6)
		for i := range hex {
			a := float64(i)*math.Pi/3 + math.Pi/6
			hex[i] = [2]float64{0.7 * math.Cos(a), 0.7 * math.Sin(a)}
		}
		poly(icCyan, hex...)
		c.Disc(ix, iy, rad(0.22), pick(color.RGBA{10, 30, 40, 255}))
	case iconNDB:
		for ring := 1; ring <= 3; ring++ {
			n := ring * 8
			for i := 0; i < n; i++ {
				a := float64(i) * 2 * math.Pi / float64(n)
				rr := float64(ring) * 0.25
				c.Disc(int(cx+rr*s*math.Cos(a)), int(cy+rr*s*math.Sin(a)), 1, pick(magenta))
			}
		}
		c.Disc(ix, iy, rad(0.12), pick(magenta))
	case iconUser:
		c.Fill(image.Rect(int(cx-0.5*s), int(cy-0.5*s), int(cx+0.5*s), int(cy+0.5*s)), pick(icOrange))
	case iconRunway:
		poly(icGrey, [2]float64{-0.9, 0.35}, [2]float64{0.75, -0.6}, [2]float64{0.9, -0.35}, [2]float64{-0.75, 0.6})
		poly(icGrey, [2]float64{-0.2, -0.75}, [2]float64{0.05, -0.8}, [2]float64{0.25, 0.75}, [2]float64{0, 0.8})
	case iconFreq:
		// radio waves: quarter rings from the lower left
		q := c.Sub(image.Rect(int(cx-0.5*s), r.Min.Y, r.Max.X, int(cy+0.5*s)))
		for i := 1; i <= 3; i++ {
			q.Ring(int(cx-0.5*s), int(cy+0.5*s), rad(0.4*float64(i)), 2, pick(icCyan))
		}
		c.Disc(int(cx-0.5*s), int(cy+0.5*s), rad(0.15), pick(icGrey))
	case iconVNAV:
		line(white, 2, -0.9, -0.5, 0, -0.5)
		line(magenta, 2, 0, -0.5, 0.5, 0.3)
		line(icCyan, 2, 0.5, 0.3, 0.9, 0.3)
		c.Disc(ix, int(cy-0.5*s), 2, pick(magenta))
	case iconTrip:
		poly(icGrey, [2]float64{-0.9, 0.5}, [2]float64{0.9, 0.2}, [2]float64{0.9, 0.5}, [2]float64{-0.9, 0.8})
		line(yellow, 3, -0.2, 0.4, 0.6, -0.8)
		c.Ring(int(cx-0.1*s), int(cy+0.3*s), rad(0.35), 1, pick(icGrey))
	case iconFuel:
		c.FillRound(image.Rect(int(cx-0.55*s), int(cy-0.7*s), int(cx+0.25*s), int(cy+0.8*s)), 2, pick(icGreen))
		c.Fill(image.Rect(int(cx-0.4*s), int(cy-0.55*s), int(cx+0.1*s), int(cy-0.2*s)), pick(white))
		line(icGrey, 2, 0.25, -0.3, 0.7, -0.3)
		line(icGrey, 2, 0.7, -0.3, 0.7, 0.5)
	case iconDALT:
		c.Ring(ix, iy, rad(0.7), 2, pick(icGrey))
		line(white, 2, 0, 0, 0.45, -0.35)
		poly(icOrange, [2]float64{-0.9, -0.9}, [2]float64{-0.2, -0.7}, [2]float64{-0.2, -0.45}, [2]float64{-0.9, -0.55})
	case iconRAIM:
		c.Fill(image.Rect(int(cx-0.8*s), int(cy-0.3*s), int(cx-0.2*s), int(cy+0.3*s)), pick(icBlue))
		c.Fill(image.Rect(int(cx+0.2*s), int(cy-0.3*s), int(cx+0.8*s), int(cy+0.3*s)), pick(icBlue))
		c.Disc(ix, iy, rad(0.22), pick(icGrey))
	case iconTimer:
		c.Disc(ix, int(cy+0.1*s), rad(0.7), pick(icOrange))
		c.Disc(ix, int(cy+0.1*s), rad(0.55), pick(white))
		line(icBlue, 2, 0, 0.1, 0, -0.3)
		line(icBlue, 2, 0, 0.1, 0.3, 0.25)
		c.Fill(image.Rect(int(cx-0.12*s), int(cy-0.9*s), int(cx+0.12*s), int(cy-0.6*s)), pick(icOrange))
	case iconSched:
		c.FillRound(image.Rect(int(cx-0.6*s), int(cy-0.8*s), int(cx+0.6*s), int(cy+0.8*s)), 2, pick(white))
		c.Ring(ix, iy, rad(0.35), 2, pick(icBlue))
		line(icBlue, 1, 0, 0, 0, -0.25)
	case iconChecklist:
		c.FillRound(image.Rect(int(cx-0.6*s), int(cy-0.8*s), int(cx+0.6*s), int(cy+0.8*s)), 2, pick(white))
		for i := 0; i < 3; i++ {
			y := -0.4 + float64(i)*0.4
			line(icGreen, 2, -0.45, y, -0.3, y+0.12)
			line(icGreen, 2, -0.3, y+0.12, -0.1, y-0.12)
			line(icGrey, 1, 0, y, 0.45, y)
		}
	case iconLogs:
		c.FillRound(image.Rect(int(cx-0.7*s), int(cy-0.7*s), int(cx+0.2*s), int(cy+0.6*s)), 2, pick(icGrey))
		c.FillRound(image.Rect(int(cx-0.3*s), int(cy-0.5*s), int(cx+0.7*s), int(cy+0.8*s)), 2, pick(white))
	case iconClean:
		c.RoundRect(image.Rect(int(cx-0.9*s), int(cy-0.45*s), int(cx+0.9*s), int(cy+0.45*s)), 3, 2, pick(icGrey))
		line(white, 1, -0.5, -0.2, -0.2, 0.2)
		line(white, 1, 0.2, -0.25, 0.5, 0.15)
	case iconCatalog, iconPreview:
		// a waypoint list: three lines, each with a coloured mark
		x0 := -0.6
		if ic == iconPreview {
			x0 = 0.05
			line(magenta, 2, -0.9, 0.5, -0.35, -0.1)
			drawPlane(c, int(cx-0.45*s), int(cy-0.35*s), rad(0.35), 60, pick(white))
		}
		c.FillRound(image.Rect(int(cx+x0*s), int(cy-0.8*s), int(cx+(x0+0.85)*s), int(cy+0.8*s)), 2, pick(white))
		for i, col := range []color.RGBA{magenta, icCyan, icCyan} {
			y := -0.45 + float64(i)*0.45
			line(icGrey, 1, x0+0.1, y, x0+0.5, y)
			c.Disc(int(cx+(x0+0.65)*s), int(cy+y*s), max(1, rad(0.08)), pick(col))
		}
	case iconPTK:
		line(icGrey, 1, -0.9, -0.45, 0.9, -0.45)
		line(magenta, 2, -0.9, 0.2, 0.9, 0.2)
		line(magenta, 1, -0.6, -0.45, -0.3, 0.2)
		drawPlane(c, int(cx+0.3*s), int(cy+0.2*s), rad(0.4), 90, pick(white))
	case iconNotam:
		poly(icBlue, [2]float64{0, -0.85}, [2]float64{0.75, 0.65}, [2]float64{-0.75, 0.65})
		line(yellow, 3, 0, -0.35, 0, 0.2)
		c.Disc(ix, int(cy+0.42*s), 2, pick(yellow))
	case iconAirspace:
		c.RoundRect(image.Rect(int(cx-0.7*s), int(cy-0.7*s), int(cx+0.7*s), int(cy-0.3*s)), rad(0.2), 2, pick(icCyan))
		line(icCyan, 2, -0.7, -0.5, -0.45, 0.7)
		line(icCyan, 2, 0.7, -0.5, 0.45, 0.7)
		line(icCyan, 2, -0.45, 0.7, 0.45, 0.7)
	}
}

// drawPlane draws a small top-view aircraft pointing hdg degrees.
func drawPlane(c *gfx.Canvas, x, y, size int, hdg float64, col color.Color) {
	s := float64(size)
	a := geo.Rad(hdg)
	rot := func(px, py float64) [2]float64 {
		return [2]float64{float64(x) + (px*math.Cos(a)-py*math.Sin(a))*s, float64(y) + (px*math.Sin(a)+py*math.Cos(a))*s}
	}
	shape := [][][2]float64{
		{{-0.12, -1}, {0.12, -1}, {0.12, 1}, {-0.12, 1}},           // fuselage
		{{-1, -0.05}, {1, -0.05}, {1, 0.25}, {-1, 0.25}},           // wings
		{{-0.45, 0.75}, {0.45, 0.75}, {0.45, 0.95}, {-0.45, 0.95}}, // tail
	}
	for _, part := range shape {
		q := make([][2]float64, len(part))
		for i, p := range part {
			q[i] = rot(p[0], p[1])
		}
		c.FillPoly(q, col)
	}
}

// drawDirectSymbol draws the Direct-To symbol: a "D" crossed by an arrow.
func drawDirectSymbol(c *gfx.Canvas, x, y, size int, col color.Color) {
	s := float64(size)
	fx, fy := float64(x), float64(y)
	// D: vertical bar and a half ring
	c.ThickLine(x-size/3, y-size/2, x-size/3, y+size/2, 2, col)
	prev := [2]int{x - size/3, y - size/2}
	for i := 1; i <= 12; i++ {
		a := -math.Pi/2 + float64(i)*math.Pi/12
		p := [2]int{x - size/3 + int(0.55*s*math.Cos(a)), y + int(0.5*s*math.Sin(a))}
		c.ThickLine(prev[0], prev[1], p[0], p[1], 2, col)
		prev = p
	}
	// arrow through it
	c.ThickLine(x-size, y, x+size/2, y, 2, col)
	c.FillPoly([][2]float64{{fx + 0.45*s, fy - 0.3*s}, {fx + s, fy}, {fx + 0.45*s, fy + 0.3*s}}, col)
}

func drawGear(c *gfx.Canvas, cx, cy, r float64, col color.Color) {
	const teeth = 8
	var pts [][2]float64
	for i := 0; i < teeth*4; i++ {
		a := float64(i) * 2 * math.Pi / float64(teeth*4)
		rr := r
		if (i/2)%2 == 0 {
			rr = r * 0.75
		}
		pts = append(pts, [2]float64{cx + rr*math.Cos(a), cy + rr*math.Sin(a)})
	}
	c.FillPoly(pts, col)
	c.Disc(int(cx), int(cy), int(r*0.3), slateDk)
}
