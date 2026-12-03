package all

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gi275"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
)

// The GI 275's CDI button steps the CDI source once a touch: with two
// navigators, both units of GPS 1, GPS1 goes to VOR1 in one touch and back
// to GPS1 in the next. The navigators are one source, not one each.
func TestGI275CDIButtonSteps(t *testing.T) { synctest.Test(t, testGI275CDIButtonSteps) }

func testGI275CDIButtonSteps(t *testing.T) {
	r := newRig(t, 3)
	env := &navbus.Env{DB: navdb.Demo()}
	r.ins[1].AddPanel("gtn", gtn625.New(env, "screen"))
	r.ins[1].AddPanel("gns", gns530.New(env, "screen"))
	gi := gi275.New()
	r.ins[2].AddPanel("gi", gi)
	cdi := func() (labels.CDISourceRec, bool) {
		s, ok := r.ins[2].Latest(labels.CDISource, 0)
		if !ok || time.Since(s.At) > time.Second {
			return labels.CDISourceRec{}, false
		}
		return labels.DecodeCDISource(s.Rec), true
	}
	waitFor(t, "both navigators on the bus and a GPS source", 6*time.Second, func() bool {
		c, ok := cdi()
		return len(navbus.NavSources(r.ins[2].Directory())) == 2 && ok && c.Src != 0 && !c.VLOC
	})
	gi.Knob("LARGE", 1)                    // the CDI page
	touch := func() { gi.Touch(240, 424) } // its CDI button
	for _, wantVLOC := range []bool{true, false, true} {
		touch()
		waitFor(t, "the source after a touch", 3*time.Second, func() bool {
			c, ok := cdi()
			return ok && c.VLOC == wantVLOC
		})
		time.Sleep(time.Second) // the display reads the new source
	}
}
