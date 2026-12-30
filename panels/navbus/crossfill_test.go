package navbus

import (
	"encoding/json"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
)

// fakeUnit is a Planner that keeps the plan it was given.
type fakeUnit struct{ sp nav.SharedPlan }

func (u *fakeUnit) SharedPlan() nav.SharedPlan { return u.sp }
func (u *fakeUnit) AddMessage(string)          {}
func (u *fakeUnit) LoadSharedPlan(r nav.ResolvedPlan) {
	u.sp = nav.SharedPlan{OBS: r.OBS}
	for _, w := range r.Plan.Waypoints {
		u.sp.Waypoints = append(u.sp.Waypoints, nav.SharedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon})
	}
}

// fakePort is a Port with a fixed panel list and cockpit profile.
type fakePort struct {
	bus.Port
	addr   bus.Addr
	panels []bus.PanelInfo
	prof   []byte
}

func (p *fakePort) Addr() bus.Addr           { return p.addr }
func (p *fakePort) Directory() bus.Directory { return fakeDir{p: p} }
func (p *fakePort) Objects() bus.Objects     { return fakeObjects{p: p} }
func (p *fakePort) Descriptor() bus.Descriptor {
	pi, _ := p.Directory().Get(p.addr)
	return *pi.Desc
}

type fakeDir struct {
	bus.Directory
	p *fakePort
}

func (d fakeDir) Get(a bus.Addr) (bus.PanelInfo, bool) {
	for _, pi := range d.p.panels {
		if pi.Addr == a {
			return pi, true
		}
	}
	return bus.PanelInfo{}, false
}

func (d fakeDir) ByRole(role string) []bus.PanelInfo {
	var out []bus.PanelInfo
	for _, pi := range d.p.panels {
		if pi.HasRole(role) {
			out = append(out, pi)
		}
	}
	return out
}

type fakeObjects struct {
	bus.Objects
	p *fakePort
}

func (o fakeObjects) Get(owner bus.Addr, name string) (bus.Object, bool) {
	return bus.Object{Owner: owner, Name: name, Version: bus.Version{Lamport: 1}, Data: o.p.prof}, name == cockpit.ObjName
}

// A guidance change (OBS) and a plan edit made at the same moment on two
// units must not hide each other, on one GPS system or two, and a unit ends
// in the same state whichever arrives first. In the first cases the guidance has the higher version here, as when both get
// the same Lamport number and the other instance's ID is higher.
func TestGuidanceKeepsPlanEdit(t *testing.T) {
	const me, partner, other = bus.Addr(10), bus.Addr(11), bus.Addr(12)
	db := navdb.Demo()
	sharedPlan := func(idents ...string) nav.SharedPlan {
		var sp nav.SharedPlan
		for _, id := range idents {
			w := db.Find(id, geo.LatLon{Lat: -34, Lon: 151})[0]
			sp.Waypoints = append(sp.Waypoints, nav.SharedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon})
		}
		return sp
	}
	object := func(owner bus.Addr, v bus.Version, w fplWire) bus.Object {
		b, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		return bus.Object{Owner: owner, Name: ObjFPL, Version: v, Schema: FPLSchema2, Data: b}
	}
	old := sharedPlan("YSBK", "YSCN")
	obs := old
	obs.OBS = true
	edit := object(partner, bus.Version{Lamport: 7, Instance: 2}, fplWire{SharedPlan: sharedPlan("YSSY", "YSCB")})
	guidance := object(other, bus.Version{Lamport: 7, Instance: 3}, fplWire{SharedPlan: obs, GuidanceOnly: true})
	// the same two inputs made on this system and the other one, the other
	// way round: OBS on our partner, the plan edit on the other system
	oldVer := &avsys.WireVersion{Lamport: 5, Instance: 2}
	ourOBS := object(partner, bus.Version{Lamport: 7, Instance: 3}, fplWire{SharedPlan: obs, GuidanceOnly: true, PlanVersion: oldVer})
	lateOBS := object(partner, bus.Version{Lamport: 7, Instance: 1}, fplWire{SharedPlan: obs, GuidanceOnly: true, PlanVersion: oldVer})
	otherEdit := object(other, bus.Version{Lamport: 7, Instance: 2}, fplWire{SharedPlan: sharedPlan("YSSY", "YSCB")})

	for _, tc := range []struct {
		name  string
		order []bus.Object
		obs   bool
	}{
		{"guidance first", []bus.Object{guidance, edit}, false},
		{"plan edit first", []bus.Object{edit, guidance}, false},
		{"partner's newer OBS first", []bus.Object{ourOBS, otherEdit}, true},
		{"partner's newer OBS last", []bus.Object{otherEdit, ourOBS}, true},
		{"partner's older OBS first", []bus.Object{lateOBS, otherEdit}, false},
		{"partner's older OBS last", []bus.Object{otherEdit, lateOBS}, false},
		{"partner's OBS, partner's edit", []bus.Object{ourOBS, edit}, true},
		{"partner's edit, partner's OBS", []bus.Object{edit, ourOBS}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nav1 := &bus.Descriptor{Roles: []string{RoleNavSource, RoleCrossfill}}
			port := &fakePort{addr: me, panels: []bus.PanelInfo{
				{Addr: me, Short: "GTN", Unit: 2, Desc: nav1},
				{Addr: partner, Short: "GTN", Unit: 1, Desc: nav1},
				{Addr: other, Short: "GNS", Unit: 1, Desc: nav1},
				{Addr: 1, Short: "CKP", Unit: 1, Desc: &bus.Descriptor{Roles: []string{cockpit.Role}}},
			}}
			port.prof = gps2Profile(t, "GNS#1")
			u := &fakeUnit{sp: old}
			c := &Crossfill{U: u, DB: db, port: port}
			if _, same := c.partner(partner); !same {
				t.Fatal("the partner is not on this GPS system")
			}
			if ok, same := c.partner(other); !ok || same {
				t.Fatalf("the other navigator: partner %v, same system %v; want a partner on another system", ok, same)
			}
			for _, o := range tc.order {
				c.remote(o)
			}
			got := u.SharedPlan()
			if len(got.Waypoints) != 2 || got.Waypoints[0].Ident != "YSSY" || got.Waypoints[1].Ident != "YSCB" || got.OBS != tc.obs {
				t.Errorf("plan %+v; want YSSY YSCB, OBS %v", got, tc.obs)
			}
		})
	}
}

// gps2Profile is a cockpit profile with one panel on GPS 2.
func gps2Profile(t *testing.T, panel string) []byte {
	t.Helper()
	var p cockpit.Profile
	if err := p.Apply(cockpit.Edit{Op: "system", Panel: panel, Function: avsys.GPS, System: 2}); err != nil {
		t.Fatal(err)
	}
	p.Rev = cockpit.Rev{N: 1, ID: 1}
	return p.Encode()
}
