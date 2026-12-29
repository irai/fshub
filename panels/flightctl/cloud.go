package flightctl

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// Cloud, for practising instrument approaches: from the cloud base up the
// view is grey, and under it the ground shows through haze. A small
// button at the top right of the view says what is set. It opens a slider
// that sets the base, and that goes away after the choice. The base is a
// height above an airport: the one the flight plan in the navigators goes to, else
// the nearest. So one setting does for any airport. The slider lies flat, so it is
// not taken for an altitude tape. The cloud is only in this window: it is
// what the pilot sees outside, and no panel uses it.

// The button, and the slider it opens.
var (
	cloudBtn = image.Rect(530, 8, 632, 34)
	cloudBox = image.Rect(252, 40, 632, 104)
)

const (
	cloudY       = 74  // the track
	cloudFoot    = 276 // the foot of the scale
	cloudKnee    = 476 // cloudFineFt above the foot
	cloudHigh    = 560 // the highest base
	cloudClear   = 604 // a clear sky
	cloudFineFt  = 1000
	cloudRangeFt = 3000
	cloudStep    = 10 // feet, for the wheel and the CLOUD knob
	// cloudEdgeFt is how far into the cloud the last of the ground goes. At
	// the base itself the view is clear of it.
	cloudEdgeFt = 60
	// With no destination the base is above the nearest airport within
	// fieldNM. It stays above that one until it is keepNM away, so the cloud
	// does not move as the aircraft passes others.
	fieldNM = 40
	keepNM  = 10
	// The slider goes away cloudIdle after it opened, or cloudLinger after
	// the last change.
	cloudIdle   = 6 * time.Second
	cloudLinger = 1500 * time.Millisecond
)

var (
	cloudSky  = rgba(0x87909a) // the cloud from below
	cloudHaze = rgba(0xbfc6cc) // the horizon under it, and inside it
	cloudIn   = rgba(0xaab2b9)
)

// cloud is the cloud set, and the airport it is above.
type cloud struct {
	on       bool
	heightFt float64 // of the base, above the airport
	field    string  // the airport's ident, "" for none: sea level
	fieldAt  geo.LatLon
	fieldFt  float64
	dest     string     // the airport the flight plan goes to, or ""
	destAt   geo.LatLon // about where it is, when the plan says
	looked   time.Time  // when the airport was last looked for
	shut     time.Time  // when the slider goes away
}

// baseFt is the altitude of the base, above sea level.
func (k cloud) baseFt() float64 { return k.fieldFt + k.heightFt }

// open reports whether the slider shows.
func (k cloud) open(now time.Time) bool { return now.Before(k.shut) }

// foot is the altitude at the foot of the scale.
func (k cloud) foot() float64 { return math.Floor(k.fieldFt/100) * 100 }

// cloudX is where a height is on the slider. The first
// 1000 ft, where minimums are, take most of it.
func cloudX(ft float64) float64 {
	ft = clamp(ft, 0, cloudRangeFt)
	if ft <= cloudFineFt {
		return cloudFoot + ft/cloudFineFt*(cloudKnee-cloudFoot)
	}
	return cloudKnee + (ft-cloudFineFt)/(cloudRangeFt-cloudFineFt)*(cloudHigh-cloudKnee)
}

// cloudFt is the height at x: to 20 ft in the first 1000 ft,
// and to 100 ft above. clear is true past the end of the scale.
func cloudFt(x float64) (ft float64, clear bool) {
	switch {
	case x > (cloudHigh+cloudClear)/2:
		return 0, true
	case x <= cloudKnee:
		ft = (x - cloudFoot) / (cloudKnee - cloudFoot) * cloudFineFt
		return clamp(math.Round(ft/20)*20, 0, cloudFineFt), false
	}
	ft = cloudFineFt + (x-cloudKnee)/(cloudHigh-cloudKnee)*(cloudRangeFt-cloudFineFt)
	return clamp(math.Round(ft/100)*100, cloudFineFt, cloudRangeFt), false
}

// Cloud is the height of the cloud base above the airport, feet. ok is false
// when the sky is clear.
func (p *Panel) Cloud() (ft float64, ok bool) {
	k := p.cloudNow()
	return k.heightFt, k.on
}

// SetCloud sets the height of the cloud base above the airport, feet.
func (p *Panel) SetCloud(ft float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cloud.on, p.cloud.heightFt = true, ft
}

// ClearSky takes the cloud away.
func (p *Panel) ClearSky() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cloud.on = false
}

func (p *Panel) cloudNow() cloud {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cloud
}

// showCloud opens the slider for a time, or closes it with 0.
func (p *Panel) showCloud(d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cloud.shut = p.now().Add(d)
}

// slideCloud puts the slider at x.
func (p *Panel) slideCloud(x int) {
	p.showCloud(cloudLinger)
	ft, clear := cloudFt(float64(x))
	if clear {
		p.ClearSky()
		return
	}
	p.SetCloud(ft)
}

// stepCloud moves the cloud base n steps of cloudStep. Past the end of the
// scale the sky is clear, and down from there the cloud is back.
func (p *Panel) stepCloud(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := &p.cloud
	ft := float64(cloudRangeFt)
	if k.on {
		ft = k.heightFt + float64(n*cloudStep)
	} else if n > 0 {
		return
	}
	k.on = ft <= cloudRangeFt
	k.heightFt = math.Max(ft, 0)
}

// destination is the airport a flight plan goes to: the approach's, else the
// arrival's, else that of a direct-to that is not a plan waypoint, else the
// last airport of the plan. A plan that only starts at an airport has none. at
// is zero when the plan does not say where it is.
func destination(sp nav.SharedPlan) (ident string, at geo.LatLon) {
	for _, kind := range []navdb.ProcKind{navdb.Approach, navdb.Arrival} {
		for _, pr := range sp.Procs {
			if navdb.ProcKind(pr.Kind) == kind && pr.Airport != "" {
				return strings.ToUpper(pr.Airport), at
			}
		}
	}
	airport := navdb.Airport.String()
	if d := sp.Direct; d != nil && sp.DirectAt == 0 && d.Kind == airport {
		return strings.ToUpper(d.Ident), geo.LatLon{Lat: d.Lat, Lon: d.Lon}
	}
	for i := len(sp.Waypoints) - 1; i >= 0; i-- {
		if w := sp.Waypoints[i]; w.Kind == airport && (i > 0 || len(sp.Waypoints) == 1) {
			return strings.ToUpper(w.Ident), geo.LatLon{Lat: w.Lat, Lon: w.Lon}
		}
	}
	return "", at
}

// setPlan takes the destination of a navigator's flight plan.
func (p *Panel) setPlan(sp nav.SharedPlan) {
	apt, at := destination(sp)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cloud.dest != apt || p.cloud.destAt != at {
		p.cloud.dest, p.cloud.destAt, p.cloud.looked = apt, at, time.Time{}
	}
}

// lookField finds the airport the cloud is above, once a second.
func (p *Panel) lookField(now time.Time, db *navdb.DB, here geo.LatLon) {
	k := p.cloudNow()
	if db == nil || now.Sub(k.looked).Abs() < time.Second {
		return
	}
	var w *navdb.Waypoint
	if k.dest != "" {
		near := k.destAt // to tell airports of one ident apart
		if near == (geo.LatLon{}) {
			near = here
		}
		if l := db.FindKind(k.dest, navdb.Airport, near); len(l) > 0 {
			w = l[0]
		}
	}
	if w == nil && (k.field == "" || geo.Distance(here, k.fieldAt) > keepNM) {
		if l := db.Nearest(here, navdb.Airport, 1, fieldNM, nil); len(l) > 0 {
			w = l[0].W
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cloud.looked = now
	if w != nil {
		p.cloud.field, p.cloud.fieldAt, p.cloud.fieldFt = w.Ident, w.Pos, w.ElevFt
	}
}

// fog is what the cloud does to one frame.
type fog struct {
	on    bool
	in    float64 // how far the aircraft is in the cloud, 0 to 1
	visNM float64
}

// fogAt is the fog for an aircraft at altFt. The visibility goes with the
// height of the base: the runway comes in sight about where a 3° path
// leaves the cloud, whatever minimums are practised.
func (k cloud) fogAt(altFt float64) fog {
	if !k.on {
		return fog{}
	}
	t := clamp((altFt-k.baseFt())/cloudEdgeFt, 0, 1)
	path := k.heightFt / 318 // NM from the runway, on 3°
	return fog{on: true, in: t * t * (3 - 2*t), visNM: clamp(1.6*path, 1, 25)}
}

// hides is how much of something nm away the haze hides, 0 to 1.
func (f fog) hides(nm float64) float64 {
	if !f.on {
		return 0
	}
	d := nm / f.visNM
	return 1 - math.Exp(-1.6*d*d)
}

// drawHaze lays the haze over the ground, row by row: a row is as far away
// as flat ground eyeFt under the camera. What stands above the horizon is in
// the cloud.
func (f fog) drawHaze(v *gfx.Canvas, horizon, ppd, eyeFt float64) {
	hy := int(math.Round(horizon))
	v.FillGrad(image.Rect(viewRect.Min.X, viewRect.Min.Y, viewRect.Max.X, hy), cloudSky, cloudHaze)
	for y := hy; y < viewRect.Max.Y; y++ {
		down := math.Max(0.05, (float64(y)+0.5-horizon)/ppd)
		a := f.hides(math.Max(eyeFt, 50) / (metresNM * ftPerM) / math.Tan(down*math.Pi/180))
		if a < 0.01 {
			break
		}
		v.Shade(image.Rect(viewRect.Min.X, y, viewRect.Max.X, y+1), faded(cloudHaze, a))
	}
}

// name says what is set: "Cloud 500 AGL".
func (k cloud) name() string {
	if !k.on {
		return "Clear sky"
	}
	return "Cloud " + strconv.Itoa(round(k.heightFt)) + " AGL"
}

// drawCloudControl draws the button, and the slider while it is open.
func (p *Panel) drawCloudControl(c *gfx.Canvas, now time.Time) {
	k := p.cloudNow()
	c.ShadeRound(cloudBtn, 6, barShade)
	c.TextC(cloudBtn.Min.X+cloudBtn.Dx()/2, mid(cloudBtn, gfx.UISmall), k.name(), textCol, gfx.UISmall)
	if !k.open(now) {
		return
	}
	c.ShadeRound(cloudBox, 6, panelBg)
	above := "sea level"
	if k.field != "" {
		above = k.field
	}
	c.Text(cloudBox.Min.X+12, cloudBox.Min.Y+5, "Cloud base, ft above "+above, textDim, gfx.UISmall)
	if k.on { // what the altimeter reads there, to compare with the chart
		c.TextR(cloudBox.Max.X-12, cloudBox.Min.Y+5, "altitude "+strconv.Itoa(round(k.baseFt()))+" ft", textDim, gfx.UISmall)
	}
	c.Fill(image.Rect(cloudFoot, cloudY-1, cloudClear, cloudY+2), textOff)
	for _, up := range []float64{0, 200, 400, 600, 800, 1000, 2000, 3000} {
		x := round(cloudX(up))
		c.VLine(x, cloudY-4, cloudY+5, textDim)
		c.TextC(x, cloudY+11, strconv.Itoa(round(up)), textDim, gfx.UISmall)
	}
	c.VLine(cloudClear, cloudY-4, cloudY+5, textDim)
	c.TextC(cloudClear, cloudY+11, "Clear", textDim, gfx.UISmall)
	x := cloudClear
	if k.on {
		x = round(cloudX(k.heightFt))
	}
	c.Disc(x, cloudY, 8, btnLit)
	c.Ring(x, cloudY, 8, 2, textCol)
}

// faded is a colour a part see-through: a is 0 to 1.
func faded(col color.RGBA, a float64) color.NRGBA {
	return color.NRGBA{col.R, col.G, col.B, uint8(math.Round(255 * clamp(a, 0, 1)))}
}
