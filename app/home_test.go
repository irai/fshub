package app

import (
	"strings"
	"testing"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/cockpit"
)

// The home airport is set on any host and serves the navigators of all.
func TestHomeAirport(t *testing.T) {
	simPC, tablet := twoHosts(t)
	waitFor(t, "the cockpit panels", func() bool { _, a := simPC.homePage(); _, b := tablet.homePage(); return a && b })
	page, act := sysui.Page{Kind: sysui.PageHome}, systemActions{tablet}
	shows := func(a *App) string {
		secs, _ := a.homePage()
		for _, s := range secs {
			for _, it := range s.Items {
				if it.ID == setHome {
					return it.Value
				}
			}
		}
		return ""
	}
	if v := shows(tablet); v != "YSBK Bankstown" {
		t.Fatalf("shows %q at the start", v)
	}
	db := simPC.env().DB
	ysbk := db.Find("YSBK", geo.LatLon{})[0]
	db.Add(&navdb.Waypoint{Ident: "XMPA", Name: "FAR", Kind: navdb.VOR, Pos: geo.LatLon{Lat: 34, Lon: -116}})
	db.Add(&navdb.Waypoint{Ident: "XMPA", Name: "NEAR", Kind: navdb.VOR, Pos: geo.Destination(ysbk.Pos, 270, 5)})

	first := func() string { return db.Find("XMPA", geo.LatLon{})[0].Name }
	waitFor(t, "the default in use", func() bool { return first() == "NEAR" })
	if _, err := act.Set(page, setHome, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "none", func() bool { return shows(simPC) == "Not set" && first() == "FAR" })

	if _, err := act.Set(page, setHome, "XQQQ"); err == nil || !strings.Contains(err.Error(), "XQQQ") {
		t.Fatalf("an airport that is not there: %v", err)
	}
	said, err := act.Set(page, setHome, "ysbk")
	if err != nil || !strings.HasPrefix(said, "Home airport: YSBK") {
		t.Fatalf("says %q, %v", said, err)
	}
	waitFor(t, "the home airport on the other host", func() bool {
		return strings.HasPrefix(shows(simPC), "YSBK") && first() == "NEAR"
	})
	waitFor(t, "a copy on the other host", func() bool { v, _ := simPC.Opts.Store.Get(keyHome); return strings.Contains(v, "YSBK") })
}

// A home airport that an older fshub dropped from the profile comes back from
// the gateway's copy.
func TestHomeAirportKept(t *testing.T) {
	simPC, _ := twoHosts(t)
	simPC.Opts.Store.Set(keyHome, `{"ident":"YSCB","name":"Canberra","lat":-35.31,"lon":149.19}`)
	if err := simPC.SetDemo(true); err != nil { // makes it the gateway
		t.Fatal(err)
	}
	waitFor(t, "the home airport back in the profile", func() bool {
		cp, ok := simPC.cockpitPanel()
		if !ok {
			return false
		}
		h, ok := cp.Profile().HomeAirport()
		return ok && h == cockpit.Home{Ident: "YSCB", Name: "Canberra", Lat: -35.31, Lon: 149.19}
	})
}
