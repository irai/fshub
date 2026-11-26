// Package gdu is a display unit (GDU#n): a primary flight display drawn
// from the bus - attitude, airspeed, altitude, heading, an HSI coupled to
// the selected nav source, and that navigator's flight plan.
//
// It is a generic glass PFD in simple shapes, not a copy of any Garmin
// display: the clean-room rules (gns/README.md) apply. Data that is
// missing, stale or flagged Failure Warning (FAIL from the instructor)
// shows a red X, as real displays do.
package gdu

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "garmin.gdu"

// Screen size.
const (
	W = 800
	H = 480
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Display unit (PFD)", Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return New(), nil }})
}

// Panel is a display unit.
type Panel struct {
	mu    sync.Mutex
	port  bus.Port
	ctx   context.Context
	plans map[bus.Addr]nav.SharedPlan
}

// New returns a display unit.
func New() *Panel { return &Panel{plans: map[bus.Addr]nav.SharedPlan{}} }

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub gdu"
	d.Roles = []string{"display", "pfd"}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.GPSPosition, labels.CDISource,
		labels.NavSolution, labels.NavReceiver, labels.APState}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdTouch}
	d.Caps = []string{"screen.800x480"}
	return d
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	port.Objects().Watch(navbus.ObjFPL, navbus.FPLSchema2, func(o bus.Object) {
		var sp nav.SharedPlan
		if json.Unmarshal(o.Data, &sp) == nil {
			p.mu.Lock()
			p.plans[o.Owner] = sp
			p.mu.Unlock()
		}
	})
	<-ctx.Done()
	return nil
}

// fresh returns a label's record when it is usable: present, recent and
// not flagged failed.
func (p *Panel) fresh(l labels.Label, src bus.Addr) ([]byte, bool) {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return nil, false
	}
	if src == 0 {
		src = sensor.Source(port, l) // the sensor this panel reads
	}
	s, ok := port.Latest(l, src)
	if !ok || s.Status == bus.FailureWarning || s.Status == bus.NoComputedData || time.Since(s.At) > navbus.MaxAge {
		return nil, false
	}
	return s.Rec, true
}

// Colours.
var (
	sky     = color.RGBA{0x1e, 0x6e, 0xc8, 0xff}
	ground  = color.RGBA{0x8a, 0x5a, 0x2b, 0xff}
	white   = color.RGBA{0xff, 0xff, 0xff, 0xff}
	black   = color.RGBA{0, 0, 0, 0xff}
	panelBg = color.RGBA{0x10, 0x10, 0x12, 0xff}
	boxBg   = color.RGBA{0x00, 0x00, 0x00, 0xc0}
	magenta = color.RGBA{0xe0, 0x40, 0xe0, 0xff}
	green   = color.RGBA{0x40, 0xe0, 0x60, 0xff}
	cyan    = color.RGBA{0x40, 0xd0, 0xe8, 0xff}
	yellow  = color.RGBA{0xff, 0xd0, 0x20, 0xff}
	red     = color.RGBA{0xff, 0x30, 0x30, 0xff}
	grey    = color.RGBA{0x80, 0x80, 0x88, 0xff}
)

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders the display at s device pixels per pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	if s < 1 {
		s = 1
	}
	c := gfx.NewScaled(W, H, s)
	c.Fill(c.Bounds(), panelBg)
	att := image.Rect(0, 0, W, 300)
	if rec, ok := p.fresh(labels.Attitude, 0); ok {
		a := labels.DecodeAttitude(rec)
		drawAttitude(c, att, float64(a.Pitch), float64(a.Roll))
		hdg := float64(a.HeadingMag)
		c.Fill(image.Rect(W/2-45, 2, W/2+45, 38), boxBg)
		c.TextC(W/2, 20-gfx.LineH(gfx.Value)/2, pad3(hdg), white, gfx.Value)
		p.drawHSI(c, image.Pt(170, 390), 82, hdg)
	} else {
		c.Fill(att, color.RGBA{0x20, 0x20, 0x24, 0xff})
		failX(c, att, "ATTITUDE FAIL")
		failX(c, image.Rect(80, 305, 260, 478), "HDG")
	}
	if rec, ok := p.fresh(labels.AirData, 0); ok {
		ad := labels.DecodeAirData(rec)
		box(c, image.Rect(10, 125, 120, 175), strconv.Itoa(int(math.Round(float64(ad.IAS)))), "KT")
		box(c, image.Rect(W-150, 125, W-10, 175), strconv.Itoa(int(math.Round(float64(ad.AltIndFt)/10))*10), "FT")
		c.TextR(W-12, 182, strconv.Itoa(int(math.Round(float64(ad.VSFPM)/50))*50)+" FPM", white, gfx.Label)
	} else {
		failX(c, image.Rect(10, 125, 120, 175), "IAS")
		failX(c, image.Rect(W-150, 125, W-10, 175), "ALT")
	}
	p.drawAP(c)
	p.drawPlan(c, image.Rect(400, 310, W-10, H-10))
	return c.Img
}

func pad3(v float64) string {
	n := int(math.Round(v))
	n = ((n % 360) + 360) % 360
	if n == 0 {
		n = 360
	}
	s := strconv.Itoa(n)
	for len(s) < 3 {
		s = "0" + s
	}
	return s
}

func box(c *gfx.Canvas, r image.Rectangle, v, unit string) {
	c.Fill(r, boxBg)
	c.Rect(r, white)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(gfx.Value))/2, v, white, gfx.Value)
	c.Text(r.Min.X+3, r.Max.Y+2, unit, grey, gfx.Label)
}

// failX draws the red X used for failed or missing data.
func failX(c *gfx.Canvas, r image.Rectangle, what string) {
	c.ThickLine(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, 3, red)
	c.ThickLine(r.Min.X, r.Max.Y, r.Max.X, r.Min.Y, 3, red)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-gfx.LineH(gfx.Label)-4, what, red, gfx.Label)
}

func drawAttitude(c *gfx.Canvas, r image.Rectangle, pitch, roll float64) {
	cx, cy := float64(r.Min.X+r.Dx()/2), float64(r.Min.Y+r.Dy()/2)
	const pxPerDeg = 6.0
	rad := roll * math.Pi / 180
	sin, cos := math.Sin(rad), math.Cos(rad)
	// horizon line through the point pitch*px below/above the centre,
	// rotated by -roll (the world rolls opposite to the aircraft)
	off := pitch * pxPerDeg
	hx, hy := cx+off*sin, cy+off*cos
	far := float64(r.Dx() + r.Dy())
	// ground polygon: the half-plane below the horizon, clipped by drawing a big quad
	ax, ay := hx-far*cos, hy+far*sin
	bx, by := hx+far*cos, hy-far*sin
	c.Fill(r, sky)
	c.FillPoly([][2]float64{{ax, ay}, {bx, by}, {bx + far*sin, by + far*cos}, {ax + far*sin, ay + far*cos}}, ground)
	c.Line(int(ax), int(ay), int(bx), int(by), white)
	// pitch ladder every 10 degrees
	for d := -30; d <= 30; d += 10 {
		if d == 0 {
			continue
		}
		o := off - float64(d)*pxPerDeg
		mx, my := cx+o*sin, cy+o*cos
		l := 40.0
		c.Line(int(mx-l*cos), int(my+l*sin), int(mx+l*cos), int(my-l*sin), white)
	}
	// the aircraft symbol
	c.ThickLine(int(cx)-90, int(cy), int(cx)-30, int(cy), 4, yellow)
	c.ThickLine(int(cx)+30, int(cy), int(cx)+90, int(cy), 4, yellow)
	c.Disc(int(cx), int(cy), 5, yellow)
	// roll pointer
	c.Text(int(cx)-12, r.Min.Y+40, strconv.Itoa(int(math.Round(math.Abs(roll)))), white, gfx.Label)
}

// navSource is the coupled nav source from CDI_SOURCE.
func (p *Panel) navSource() (labels.CDISourceRec, bool) {
	rec, ok := p.fresh(labels.CDISource, 0)
	if !ok {
		return labels.CDISourceRec{}, false
	}
	return labels.DecodeCDISource(rec), true
}

func (p *Panel) drawHSI(c *gfx.Canvas, ctr image.Point, rad int, hdg float64) {
	c.Ring(ctr.X, ctr.Y, rad, 2, white)
	for d := 0; d < 360; d += 30 {
		a := (float64(d) - hdg) * math.Pi / 180
		x, y := float64(ctr.X)+float64(rad-12)*math.Sin(a), float64(ctr.Y)-float64(rad-12)*math.Cos(a)
		label := strconv.Itoa(d / 10)
		switch d {
		case 0:
			label = "N"
		case 90:
			label = "E"
		case 180:
			label = "S"
		case 270:
			label = "W"
		}
		c.TextC(int(x), int(y)-gfx.LineH(gfx.Label)/2, label, white, gfx.Label)
	}
	c.FillPoly([][2]float64{{float64(ctr.X), float64(ctr.Y - rad - 2)}, {float64(ctr.X - 7), float64(ctr.Y - rad - 14)}, {float64(ctr.X + 7), float64(ctr.Y - rad - 14)}}, white)

	src, ok := p.navSource()
	if !ok {
		c.TextC(ctr.X, ctr.Y+rad+4, "NO NAV SOURCE", grey, gfx.Label)
		return
	}
	var crs, dev float64
	var tf, name string
	col := magenta
	valid := false
	if src.VLOC {
		col, name = green, "VLOC1"
		if rec, ok := p.fresh(labels.NavReceiver, 0); ok {
			n := labels.DecodeNavReceiver(rec)
			crs, dev, tf, valid = float64(n.ObsCourseMag), float64(n.CdiNeedle)/127, n.ToFrom, n.CdiValid
		}
	} else {
		name = "GPS"
		p.mu.Lock()
		port := p.port
		p.mu.Unlock()
		if pi, ok := port.Directory().Get(bus.Addr(src.Src)); ok {
			name = "GPS " + pi.Name()
		}
		if rec, ok := p.fresh(labels.NavSolution, bus.Addr(src.Src)); ok {
			n := labels.DecodeNavSolution(rec)
			valid = n.Valid && n.Active
			crs = float64(n.DTKMag)
			if n.CDIScaleNM > 0 {
				dev = -float64(n.XTKNM / n.CDIScaleNM)
			}
			tf = map[uint8]string{labels.ToFromTo: "TO", labels.ToFromFrom: "FROM"}[n.ToFrom]
		}
	}
	c.TextC(ctr.X, ctr.Y+rad+4, name, col, gfx.Label)
	if !valid {
		failX(c, image.Rect(ctr.X-30, ctr.Y-30, ctr.X+30, ctr.Y+30), "")
		return
	}
	dev = math.Max(-1, math.Min(1, dev))
	a := (crs - hdg) * math.Pi / 180
	sin, cos := math.Sin(a), math.Cos(a)
	pt := func(along, across float64) (int, int) {
		return int(float64(ctr.X) + along*sin + across*cos), int(float64(ctr.Y) - along*cos + across*sin)
	}
	x0, y0 := pt(float64(rad-20), 0)
	x1, y1 := pt(40, 0)
	c.ThickLine(x0, y0, x1, y1, 4, col)
	x0, y0 = pt(-40, 0)
	x1, y1 = pt(-float64(rad-20), 0)
	c.ThickLine(x0, y0, x1, y1, 4, col)
	for _, dot := range []float64{-2, -1, 1, 2} {
		x, y := pt(0, dot*22)
		c.Circle(x, y, 3, white)
	}
	x0, y0 = pt(35, dev*44)
	x1, y1 = pt(-35, dev*44)
	c.ThickLine(x0, y0, x1, y1, 4, col)
	if tf != "" {
		c.Text(ctr.X+rad+8, ctr.Y-6, tf, white, gfx.Label)
	}
	c.Text(ctr.X+rad+8, ctr.Y-40, "CRS "+pad3(crs), col, gfx.Label)
}

func (p *Panel) drawAP(c *gfx.Canvas) {
	rec, ok := p.fresh(labels.APState, 0)
	if !ok {
		return
	}
	a := labels.DecodeAPState(rec)
	if !a.Master {
		return
	}
	modes := ""
	for _, m := range []struct {
		on bool
		s  string
	}{{a.HeadingHold, "HDG"}, {a.NavHold, "NAV"}, {a.ApproachHold, "APR"}, {a.AltitudeHold, "ALT"}, {a.VsHold, "VS"}, {a.FLC, "FLC"}} {
		if m.on {
			modes += m.s + " "
		}
	}
	c.Fill(image.Rect(10, 2, 300, 30), boxBg)
	c.Text(16, 6, "AP  "+modes, green, gfx.Label)
}

func (p *Panel) drawPlan(c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, color.RGBA{0x18, 0x18, 0x1c, 0xff})
	c.Rect(r, grey)
	src, ok := p.navSource()
	p.mu.Lock()
	sp, have := p.plans[bus.Addr(src.Src)]
	if !ok || !have {
		// no coupled source: the newest plan from any navigator
		for _, x := range p.plans {
			sp, have = x, true
		}
	}
	p.mu.Unlock()
	c.Text(r.Min.X+8, r.Min.Y+6, "FLIGHT PLAN", cyan, gfx.Label)
	if !have || (len(sp.Waypoints) == 0 && sp.Direct == nil) {
		c.Text(r.Min.X+8, r.Min.Y+34, "No flight plan", grey, gfx.Label)
		return
	}
	y := r.Min.Y + 34
	if sp.Direct != nil {
		c.Text(r.Min.X+8, y, "-D-> "+sp.Direct.Ident, magenta, gfx.Label)
		y += 22
	}
	for _, w := range sp.Waypoints {
		if y > r.Max.Y-24 {
			break
		}
		col := white
		if w.Ident == sp.Active && sp.Direct == nil {
			col = magenta
		}
		c.Text(r.Min.X+8, y, w.Ident, col, gfx.Label)
		y += 22
	}
	for _, pr := range sp.Procs {
		if y > r.Max.Y-24 {
			break
		}
		c.Text(r.Min.X+8, y, pr.Airport+"-"+pr.Ident, grey, gfx.Label)
		y += 22
	}
}

// Key implements bus.Input: "CDI" cycles the nav source (each navigator's
// GPS, then VLOC).
func (p *Panel) Key(name string, hold bool) {
	if name != "CDI" {
		return
	}
	p.mu.Lock()
	port, ctx := p.port, p.ctx
	p.mu.Unlock()
	if port == nil {
		return
	}
	srcs := navbus.NavSources(port.Directory())
	cur, _ := p.navSource()
	type opt struct {
		addr bus.Addr
		vloc bool
	}
	var opts []opt
	for _, s := range srcs {
		opts = append(opts, opt{s.Addr, false})
	}
	if len(srcs) > 0 {
		opts = append(opts, opt{srcs[0].Addr, true})
	}
	if len(opts) == 0 {
		return
	}
	next := 0
	for i, o := range opts {
		if o.addr == bus.Addr(cur.Src) && o.vloc == cur.VLOC {
			next = (i + 1) % len(opts)
		}
	}
	o := opts[next]
	go func() {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		port.Command(cctx, bus.ToRole("sim"), labels.CmdNavSourceSelect, labels.NavSourceSelectCmd{HSI: 1, Src: uint8(o.addr), VLOC: o.vloc}.Append(nil))
	}()
}

// Knob implements bus.Input.
func (p *Panel) Knob(string, int) {}

// Touch implements bus.Input: the HSI source label switches the source.
func (p *Panel) Touch(x, y int) {
	if image.Pt(x, y).In(image.Rect(80, 440, 260, 480)) {
		p.Key("CDI", false)
	}
}

// Drag implements bus.Input.
func (p *Panel) Drag(x, y, dx, dy int) {}
