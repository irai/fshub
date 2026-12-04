package gdu1210

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// drawGFC draws the annunciations of fshub's own flight control system
// (garmin.gfc600, AFCS_STATE) across the top of the PFD, the way the GFC
// 600 pilot's guide describes them on a Garmin PFD (GFC 600 PG 1.5): the
// active lateral mode left in green with the armed one in white, AP, YD
// and FD status in the middle, the active vertical mode and its reference
// right in green with the armed ones in white. A mode that changed by
// itself flashes for 10 seconds; an autopilot disconnect flashes AP in
// amber (normal) or red (abnormal).
func drawGFC(c *gfx.Canvas, st state) {
	a := st.afcs
	if !a.FD && !a.AP && !a.YD && a.Alert == "" {
		return
	}
	blink := st.now.UnixMilli()/300%2 == 0
	if st.now.IsZero() {
		blink = time.Now().UnixMilli()/300%2 == 0
	}
	// wider than the simulator autopilot's strip: it has YD and a second
	// armed vertical mode; the top of the altitude tape is free
	r := image.Rect(104, 0, 510, 26)
	c.Fill(r, color.RGBA{0x10, 0x10, 0x12, 0xe8})
	mode := func(x int, s string, flash bool, right bool) int {
		if s == "" {
			return 0
		}
		w := gfx.TextW(s, efis.Body)
		if right {
			x -= w
		}
		if flash && !blink {
			c.Fill(image.Rect(x-2, r.Min.Y+2, x+w+2, r.Max.Y-2), efis.Green)
			c.Text(x, r.Min.Y+4, s, efis.Black, efis.Body)
		} else {
			c.Text(x, r.Min.Y+4, s, efis.Green, efis.Body)
		}
		return w
	}
	if a.FD || a.AP {
		w := mode(r.Min.X+6, a.LatActive, a.LatFlash, false)
		c.Text(r.Min.X+6+max(w, 34)+8, r.Min.Y+4, a.LatArmed, efis.White, efis.Body)
		vert := a.VertActive
		switch vert {
		case "ALT":
			vert += " " + strconv.Itoa(int(a.SelAltFt)) + "FT"
		case "VS":
			vert += " " + strconv.Itoa(int(a.VSRefFPM)) + "FPM"
		case "IAS":
			vert += " " + strconv.Itoa(int(a.IASRefKt+0.5)) + "KT"
		}
		w = mode(r.Max.X-6, vert, a.VertFlash, true)
		armed := a.VertArm1
		if a.VertArm2 != "" {
			armed += " " + a.VertArm2
		}
		c.TextR(r.Max.X-6-w-8, r.Min.Y+4, armed, efis.White, efis.Body)
	}
	// AP, YD and FD status in the middle; AP flashes after a disconnect
	mid := r.Min.X + 170
	switch {
	case a.Alert == "AP" && a.Flash:
		col := efis.Yellow
		if a.AlertLevel == labels.AlertWarning {
			col = efis.Red
		}
		if blink {
			c.TextC(mid, r.Min.Y+4, "AP", col, efis.Body)
		}
	case a.AP:
		c.TextC(mid, r.Min.Y+4, "AP", efis.Green, efis.Body)
	case a.FD:
		c.TextC(mid, r.Min.Y+4, "FD", efis.White, efis.Body)
	}
	if a.YD {
		c.TextC(mid+30, r.Min.Y+4, "YD", efis.Green, efis.Body)
	}
}
