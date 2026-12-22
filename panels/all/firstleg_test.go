package all

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	gnsunit "github.com/irai/fshub/gns/unit"
	gtnunit "github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels/garmin/g1000"
	"github.com/irai/fshub/panels/garmin/gnc355"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/garmin/gtn635"
	"github.com/irai/fshub/panels/navbus"
)

// A plan entered in the air sits on its first leg on every navigator, also
// when the aircraft is already past the plan's first waypoints, whichever
// navigator it is entered on; and every navigator's map draws that leg.
// User report 2026-12-22: the plan went to the last leg entered, and the
// GTN 635's and GNS 530's maps, which leave out the legs already flown,
// showed no route.
func TestNewPlanOnTheFirstLegOnEveryNavigator(t *testing.T) {
	synctest.Test(t, testNewPlanOnTheFirstLegOnEveryNavigator)
}

func testNewPlanOnTheFirstLegOnEveryNavigator(t *testing.T) {
	ins, _, plane := demoRig(t, 3)
	env := &navbus.Env{DB: navdb.Demo()}
	type navigator struct {
		name string
		u    interface {
			navbus.Planner
			Solution() nav.Solution
		}
		draw func() image.Image
	}
	g530, g625, g635 := gns530.New(env, "gns530"), gtn625.New(env, "gtn625"), gtn635.New(env, "gtn635")
	g355 := gnc355.New(env, "gnc355")
	pfd, mfd := g1000.New(env, "pfd", g1000.PFD), g1000.New(env, "mfd", g1000.MFD)
	for i, p := range []bus.Panel{g530, g625, g635, g355, pfd, mfd} {
		ins[1+i%2].AddPanel([]string{"gns530", "gtn625", "gtn635", "gnc355", "pfd", "mfd"}[i], p)
	}
	navs := []navigator{
		{"GNS 530", g530.U, func() image.Image { return g530.U.Draw() }},
		{"GTN 625", g625.U, func() image.Image { return g625.U.Draw() }},
		{"GTN 635", g635.U, func() image.Image { return g635.U.Draw() }},
		{"GNC 355", g355.U, func() image.Image { return g355.U.Draw() }},
		{"G1000 PFD", pfd.U, func() image.Image { return pfd.U.Draw() }},
		{"G1000 MFD", mfd.U, func() image.Image { return mfd.U.Draw() }},
	}
	waitFor(t, "every navigator has the position", 10*time.Second, func() bool {
		for _, n := range navs {
			if n.u.Solution().GSKt < 50 {
				return false
			}
		}
		return plane() != nil
	})
	// past the start-up pages, and to each unit's map
	time.Sleep(10 * time.Second)
	for range 4 {
		g530.U.Press(gnsunit.KeyENT)
		time.Sleep(time.Second)
	}
	for _, u := range []*gtnunit.Unit{g625.U, g635.U} {
		for range 2 {
			u.Touch(540, 210) // Continue
			time.Sleep(time.Second)
		}
		u.Touch(100, 60) // Map
	}
	g355.U.Touch(110, 47)           // Map
	g355.U.Drag(300, 150, 0, -120)  // this unit shows little behind the aircraft: pan there
	pressSoftkey(t, pfd.U, "INSET") // the PFD's inset map
	pfd.Knob("RANGE", 2)
	if _, title := g530.U.Page(); title != "MAP" {
		t.Fatalf("the GNS 530 is on %q, want its map", title)
	}
	for name, u := range map[string]*gtnunit.Unit{"GTN 625": g625.U, "GTN 635": g635.U, "GNC 355": g355.U} {
		if u.Page() != "Map" {
			t.Fatalf("the %s is on %q, want its map", name, u.Page())
		}
	}
	save := func(when string) {
		dir := os.Getenv("GTN_SCREENSHOTS")
		if dir == "" {
			return
		}
		for _, n := range navs {
			f, err := os.Create(filepath.Join(dir, "first-leg-"+when+"-"+strings.ReplaceAll(n.name, " ", "-")+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, n.draw())
			f.Close()
		}
	}

	// the aircraft flies east from YSBK: past YSHW and YSBK along their legs
	route := []string{"YSCN", "YSHW", "YSBK", "YSSY"}
	clear := func(by navigator) {
		t.Helper()
		by.u.LoadSharedPlan(nav.Resolve(nav.SharedPlan{}, env.DB, nil))
		waitFor(t, "the plan deleted on the "+by.name, 5*time.Second, func() bool {
			for _, n := range navs {
				if idents(n.u.SharedPlan()) != "" {
					return false
				}
			}
			return true
		})
	}
	for _, by := range navs {
		clear(by)
		// one waypoint at a time, as a pilot enters it
		for i, id := range route {
			sp := by.u.SharedPlan()
			w := env.DB.Find(id, geo.LatLon{Lat: -34, Lon: 151})[0]
			sp.Waypoints = append(sp.Waypoints, nav.SharedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon})
			by.u.LoadSharedPlan(nav.Resolve(sp, env.DB, nil))
			time.Sleep(2 * time.Second)
			for _, n := range navs {
				got, s := n.u.SharedPlan(), n.u.Solution()
				if want := strings.Join(route[:i+1], " "); idents(got) != want {
					t.Fatalf("entered on the %s: the %s has %q, want %q", by.name, n.name, idents(got), want)
				}
				if i > 0 && s.ToIdent != route[1] {
					t.Fatalf("%v entered on the %s: the %s flies to %s, want the first leg, to %s", route[:i+1], by.name, n.name, s.ToIdent, route[1])
				}
			}
		}
	}
	save("with")
	inset := image.Rect(4, 452, 252, 712) // of the PFD, whose HSI is magenta too
	with := map[string]map[image.Point]bool{}
	for _, n := range navs {
		with[n.name] = magenta(n.draw())
	}
	clear(navs[0])
	save("without")
	for _, n := range navs {
		without, leg := magenta(n.draw()), 0
		for p := range with[n.name] {
			if !without[p] && (n.name != "G1000 PFD" || p.In(inset)) {
				leg++
			}
		}
		if leg < 40 {
			t.Errorf("the %s's map does not draw the first leg: %d magenta pixels more than with no plan", n.name, leg)
		}
	}
}

// magenta is the pixels in the active leg's colour.
func magenta(img image.Image) map[image.Point]bool {
	ps := map[image.Point]bool{}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA); c.R > 200 && c.G < 80 && c.B > 200 {
				ps[image.Pt(x, y)] = true
			}
		}
	}
	return ps
}
