package flightctl

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain/relief"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The outside view: the aircraft from behind over the real ground, so it is
// seen to move and turn. The ground is the terrain fshub already has, drawn
// by the renderer of the synthetic vision displays (efis.SVT), with the
// runways of the navigation data. Lines on the ground every half mile show
// the movement where the land has no features of its own. There is nothing
// made up in it: no trees, fields or buildings.

// The camera.
const (
	camBackM = 29.0                   // metres behind the aircraft
	camDown  = 9.0                    // degrees it looks down
	camUpM   = 0.6                    // metres it aims over the aircraft
	fovDeg   = 54.0                   // width of the picture
	camTurn  = 700 * time.Millisecond // it follows a turn this much later
)

// How fast the aircraft shown takes a new attitude, degrees a second. The
// demo aircraft's own pilot changes bank and pitch at once.
const (
	rollRate  = 45.0
	pitchRate = 12.0
)

const (
	metresNM = 1852.0
	ftPerM   = 1 / 0.3048
	// clearFt is the least height over the ground the view is drawn from.
	// The demo aircraft has no ground: it can fly under it.
	clearFt = 15.0
)

var (
	skyTop    = rgba(0x3f7fc4)
	skyLow    = rgba(0xbcd6ea)
	groundFar = rgba(0x8fae9f) // all there is without terrain data
	groundLow = rgba(0x4a7a48)
)

// scene is what the view keeps from one frame to the next.
type scene struct {
	set         bool
	at          time.Time
	moves       int
	cam         float64 // the camera's true heading
	pitch, roll float64 // the attitude shown
	cache       relief.Cache
	plane       raster
}

// follow moves the camera and the attitude shown to the aircraft's.
func (s *scene) follow(now time.Time, a angles, moves int) {
	dt := now.Sub(s.at).Seconds()
	if !s.set || moves != s.moves || dt > 1 || dt < 0 {
		s.cam, s.pitch, s.roll = a.hdg, a.pitch, a.roll
	} else {
		s.cam = geo.Norm360(s.cam + geo.Norm180(a.hdg-s.cam)*(1-math.Exp(-dt/camTurn.Seconds())))
		s.pitch += clamp(a.pitch-s.pitch, -pitchRate*dt, pitchRate*dt)
		s.roll += clamp(a.roll-s.roll, -rollRate*dt, rollRate*dt)
	}
	s.set, s.at, s.moves = true, now, moves
}

// drawScene draws the outside view in viewRect. It reports whether the
// aircraft is under the ground.
func (p *Panel) drawScene(c *gfx.Canvas, now time.Time, pl place, a angles, moves int) (under bool) {
	s := &p.scene
	s.follow(now, a, moves)
	v := c.Sub(viewRect)
	mid := [2]float64{float64(viewRect.Dx()) / 2, float64(viewRect.Dy()) / 2}
	ppd := float64(viewRect.Dx()) / fovDeg

	elev, terrain, db := flat, false, (*navdb.DB)(nil)
	if p.env != nil {
		db = p.env.DB
		if t := p.env.TerrainNow(); t != nil {
			elev, terrain = t.Sampler(), true
		}
	}
	alt := pl.altFt
	if g, ok := elev(pl.pos); !ok {
		elev, terrain = flat, false // none here: not loaded yet, or no data
	} else if alt < g {
		alt, under = g+clearFt, terrain
	}
	sin, cos := math.Sincos(camDown * math.Pi / 180)
	eye := geo.Destination(pl.pos, s.cam+180, camBackM*cos/metresNM)
	eyeAlt := alt + (camBackM*sin+camUpM)*ftPerM
	if g, ok := elev(eye); ok {
		eyeAlt = math.Max(eyeAlt, g+clearFt)
	}
	svt := efis.SVT{OK: true, Here: eye, AltFt: eyeAlt, HeadingTrue: s.cam, Pitch: -camDown,
		CX: mid[0], CY: mid[1], PxPerDeg: ppd, Terrain: elev, Cache: &s.cache, Haze: skyLow}

	_, hy := svt.Point(0, 0)
	horizon := int(math.Round(hy))
	v.FillGrad(image.Rect(viewRect.Min.X, viewRect.Min.Y, viewRect.Max.X, horizon), skyTop, skyLow)
	if terrain {
		// the haze the terrain ends in: nothing darker shows at its edge
		v.Fill(image.Rect(viewRect.Min.X, horizon, viewRect.Max.X, viewRect.Max.Y), skyLow)
		svt.DrawTerrain(v)
	} else {
		v.FillGrad(image.Rect(viewRect.Min.X, horizon, viewRect.Max.X, viewRect.Max.Y), groundFar, groundLow)
	}
	agl := alt
	if g, ok := elev(pl.pos); ok {
		agl = math.Max(0, alt-g)
	}
	// from higher up the nearest ground in the picture is further away
	reach := clamp(agl/1000*2.5, 5, 10)
	hills := newRidges(svt, 2*reach)
	groundLines(v, svt, hills, pl.pos, agl, reach)
	runways(v, svt, hills, db, reach)

	cam := axesOf(s.cam, -camDown, 0)
	focal := mid[0] / math.Tan(fovDeg/2*math.Pi/180)
	s.plane.draw(v, viewRect, axesOf(a.hdg, s.pitch, s.roll), cam, cam.f.mul(-camBackM).add(vec{0, 0, camUpM}), focal, mid)
	return under
}

// flat is the ground without terrain data: sea level.
func flat(geo.LatLon) (float64, bool) { return 0, true }

// The ground lines.
const (
	lineEveryNM = 0.5
	lineAlpha   = 0.4 // of the nearest
	azLimit     = 60  // degrees off the camera's heading, past the picture's edge
)

var lineCol = rgba(0xe8f0d8)

// spot is a point of the ground in the picture. ok is false when it is out
// of the picture, or a hill hides it.
type spot struct {
	x, y, nm float64
	ok       bool
}

func look(v efis.SVT, hills *ridges, p geo.LatLon) spot {
	ft, ok := v.Terrain(p)
	if !ok {
		return spot{}
	}
	az, el, nm := v.Look(p, ft)
	if math.Abs(az) > azLimit || hills.hide(az, el, nm) {
		return spot{}
	}
	x, y := v.Point(az, el)
	return spot{x, y, nm, true}
}

// groundLines draws lines on the ground along the meridians and parallels,
// every half mile, fading with distance. The lines stay where they are on
// the ground; hills hide those behind them.
func groundLines(c *gfx.Canvas, v efis.SVT, hills *ridges, here geo.LatLon, agl, reach float64) {
	every := lineEveryNM
	for h := agl; h > 8000; h /= 2 {
		every *= 2
		reach *= 1.5
	}

	// The meridians are placed with the cosine of a fixed latitude, that of
	// the nearest whole degree: with the aircraft's own they would slide
	// along the ground as it flies north or south.
	cosl := math.Max(0.02, math.Cos(math.Round(here.Lat)*math.Pi/180))
	n0, e0 := here.Lat*60, here.Lon*60*cosl
	at := func(n, e float64) spot {
		s := look(v, hills, geo.LatLon{Lat: n / 60, Lon: geo.Norm180(e / 60 / cosl)})
		s.ok = s.ok && s.nm > 0.03 && s.nm < reach
		return s
	}
	seg := func(a, b spot) {
		if !a.ok || !b.ok {
			return
		}
		nm := math.Min(a.nm, b.nm)
		softLine(c, a.x, a.y, b.x, b.y, clamp(0.5/nm, 0.35, 1.6), lineCol, lineAlpha*(1-nm/reach))
	}
	// along a line the points are close together near the aircraft
	line := func(off float64, at func(t float64) spot) {
		var last spot
		for t := -reach; t <= reach; t += clamp(0.2*math.Hypot(off, t), 0.03, 0.25) {
			q := at(t)
			seg(last, q)
			last = q
		}
	}
	for k := math.Ceil((n0 - reach) / every); k*every <= n0+reach; k++ {
		line(k*every-n0, func(t float64) spot { return at(k*every, e0+t) })
	}
	for k := math.Ceil((e0 - reach) / every); k*every <= e0+reach; k++ {
		line(k*every-e0, func(t float64) spot { return at(n0+t, k*every) })
	}
}

// ridges is how high the ground reaches in each direction from the camera
// up to each distance, to tell what a hill hides.
type ridges struct {
	top [ridgeAz][ridgeNM]float64 // degrees above the horizon
	k   float64                   // distances step by this factor
}

const (
	ridgeAz   = 41
	ridgeNM   = 40
	ridgeNear = 0.05 // the first distance, NM
	// ridgeSlack is how far under a ridge still shows, degrees: the ridges
	// are only a sample of the ground.
	ridgeSlack = 0.25
)

func newRidges(v efis.SVT, reach float64) *ridges {
	r := &ridges{k: math.Pow(reach/ridgeNear, 1/float64(ridgeNM-1))}
	near := geo.NewLocal(v.Here, 0.05)
	for i := range r.top {
		az := azLimit * (2*float64(i)/(ridgeAz-1) - 1)
		top, nm := -90.0, ridgeNear
		for j := range r.top[i] {
			if ft, ok := v.Terrain(near.Destination(v.HeadingTrue+az, nm)); ok {
				top = math.Max(top, math.Atan((ft-v.AltFt)/(nm*metresNM*ftPerM))*180/math.Pi)
			}
			r.top[i][j] = top
			nm *= r.k
		}
	}
	return r
}

// hide reports whether the ground nearer the camera hides a point.
func (r *ridges) hide(az, el, nm float64) bool {
	i := int(math.Round((az/azLimit + 1) / 2 * (ridgeAz - 1)))
	j := int(math.Log(nm/ridgeNear)/math.Log(r.k)) - 1
	if i < 0 || i >= ridgeAz || j < 0 {
		return false
	}
	return el < r.top[i][min(j, ridgeNM-1)]-ridgeSlack
}

// The runways.
const (
	runwayPieceNM = 0.033 // 200 ft: a dash of the centre line, and the gap after it
	runwayMaxNM   = 4.0   // the markings show this close
)

var (
	runwayCol  = rgba(0x565a60)
	runwayMark = rgba(0xf0f0ec)
)

// runways draws the runways near the aircraft, on the ground, in pieces, so
// the rest of one still shows when a part of it is behind the camera. Like
// the synthetic vision displays it draws each through the airport's
// reference point along the heading its name gives: the navigation data has
// no runway ends.
func runways(c *gfx.Canvas, v efis.SVT, hills *ridges, db *navdb.DB, reach float64) {
	if db == nil {
		return
	}
	for _, w := range db.InBox(v.Here, reach) {
		dist := geo.Distance(v.Here, w.Pos)
		if w.Kind != navdb.Airport || dist > reach {
			continue
		}
		mv := w.MagVar
		if math.IsNaN(mv) {
			mv = 0
		}
		for _, r := range w.Runways {
			hdg, ok := efis.RunwayHeading(r.Name)
			if !ok || r.LengthFt <= 0 {
				continue
			}
			hdg += mv
			long := float64(r.LengthFt) / (metresNM * ftPerM)
			half := float64(max(r.WidthFt, 75)) / 2 / (metresNM * ftPerM)
			n := max(1, round(long/runwayPieceNM))
			if dist > runwayMaxNM {
				n = min(n, 8)
			}
			var last [3]spot // left edge, middle, right edge
			for i := 0; i <= n; i++ {
				m := geo.Destination(w.Pos, hdg, long*(float64(i)/float64(n)-0.5))
				at := [3]spot{look(v, hills, geo.Destination(m, hdg-90, half)), look(v, hills, m), look(v, hills, geo.Destination(m, hdg+90, half))}
				if i > 0 && at[0].ok && at[2].ok && last[0].ok && last[2].ok {
					c.FillPoly([][2]float64{{last[0].x, last[0].y}, {last[2].x, last[2].y}, {at[2].x, at[2].y}, {at[0].x, at[0].y}}, runwayCol)
					if d := at[1].nm; d < runwayMaxNM {
						a, wide := 1-d/runwayMaxNM, clamp(0.5/d, 0.5, 3)
						for _, e := range []int{0, 2} {
							softLine(c, last[e].x, last[e].y, at[e].x, at[e].y, wide, runwayMark, a)
						}
						if i%2 == 0 && last[1].ok && at[1].ok {
							softLine(c, last[1].x, last[1].y, at[1].x, at[1].y, wide, runwayMark, a)
						}
						if i == 1 {
							softLine(c, last[0].x, last[0].y, last[2].x, last[2].y, wide, runwayMark, a)
						}
						if i == n {
							softLine(c, at[0].x, at[0].y, at[2].x, at[2].y, wide, runwayMark, a)
						}
					}
				}
				last = at
			}
		}
	}
}

// softLine draws a line w panel pixels wide with smooth edges. A line
// thinner than a pixel is drawn fainter, so it stays whole where it is far
// away instead of breaking up into dashes.
func softLine(c *gfx.Canvas, x0, y0, x1, y1, w float64, col color.RGBA, alpha float64) {
	s := float64(c.S)
	x0, y0, x1, y1, w = x0*s, y0*s, x1*s, y1*s, w*s
	alpha *= math.Min(1, w)
	w = math.Max(1, w)
	b := c.Bounds()
	lo := [2]int{b.Min.X * c.S, b.Min.Y * c.S}
	hi := [2]int{b.Max.X * c.S, b.Max.Y * c.S}
	// step along the longer way, u, and spread over the other, v
	u, v := 0, 1
	if math.Abs(y1-y0) > math.Abs(x1-x0) {
		u, v = 1, 0
		x0, y0, x1, y1 = y0, x0, y1, x1
	}
	if x0 > x1 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	if x1-x0 < 1e-6 || alpha < 0.01 {
		return
	}
	slope := (y1 - y0) / (x1 - x0)
	half := w / 2 * math.Hypot(1, slope)
	for i := max(lo[u], int(math.Floor(x0))); i < min(hi[u], int(math.Ceil(x1))); i++ {
		// how much of this column the line covers, so pieces join evenly
		share := math.Min(x1, float64(i+1)) - math.Max(x0, float64(i))
		m := y0 + (clamp(float64(i)+.5, x0, x1)-x0)*slope
		for j := max(lo[v], int(math.Floor(m-half))); j < min(hi[v], int(math.Ceil(m+half))); j++ {
			cover := math.Min(m+half, float64(j+1)) - math.Max(m-half, float64(j))
			a := float32(alpha * share * math.Min(1, cover))
			at := [2]int{}
			at[u], at[v] = i, j
			o := c.Img.PixOffset(at[0], at[1])
			q := c.Img.Pix[o : o+3]
			q[0] += uint8(int(a * (float32(col.R) - float32(q[0]))))
			q[1] += uint8(int(a * (float32(col.G) - float32(q[1]))))
			q[2] += uint8(int(a * (float32(col.B) - float32(q[2]))))
		}
	}
}
