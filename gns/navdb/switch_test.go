package navdb

import (
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// A source that is off is out of the database, and nothing puts it back: the
// simulator's lists, a lookup or a fetch. User waypoints stay.
func TestSetAllow(t *testing.T) {
	ref := geo.LatLon{Lat: -34, Lon: 151}
	db := Demo()
	db.Add(NewUserWaypoint("MINE", "", ref))
	db.SetAllow(func(k Kind, s Source) bool { return k != Airport })
	if n := db.Counts()[KindSource{Airport, SourceDemo}]; n != 0 {
		t.Fatalf("%d airports", n)
	}
	if len(db.Find("MINE", ref)) != 1 || len(db.FindKind("SY", VOR, ref)) != 1 {
		t.Fatal("more than the airports went")
	}
	if n := db.AddPartial([]*Waypoint{{Ident: "XAAA", Source: SourceSimulator, Pos: ref}}); n != 0 {
		t.Fatalf("%d airports from the list", n)
	}
	procs := NewFetchProcDB(func(string) (func() *AirportProcs, error) {
		return func() *AirportProcs {
			return NewAirportProcs(&Waypoint{Ident: "XBBB", Kind: Airport, Source: SourceSimulator, Pos: ref}, 0, nil)
		}, nil
	}, time.Second, nil)
	if l := db.FindOrFetch("XBBB", ref, procs); len(l) != 0 {
		t.Fatalf("fetched %v", l)
	}
	db.SetAllow(nil)
	if l := db.FindOrFetch("XBBB", ref, procs); len(l) != 1 {
		t.Fatal("not fetched with airports on")
	}
}

// Replace brings files back: what was there keeps its pointer, and the user
// waypoints and what only the simulator has stay.
func TestReplace(t *testing.T) {
	ref := geo.LatLon{Lat: -34, Lon: 151}
	db := Demo()
	vor := db.FindKind("SY", VOR, ref)[0]
	db.Add(NewUserWaypoint("MINE", "", ref))
	db.SetAllow(func(k Kind, s Source) bool { return k != Airport || s == SourceSimulator })
	sydney := Demo().FindKind("YSSY", Airport, ref)[0]
	db.AddPartial([]*Waypoint{{Ident: "YSSY", Source: SourceSimulator, Pos: sydney.Pos}, {Ident: "XAAA", Source: SourceSimulator, Pos: ref}})

	db.SetAllow(nil)
	db.Replace(Demo())
	if l := db.FindKind("YSSY", Airport, ref); len(l) != 1 || l[0].Source != SourceDemo {
		t.Fatalf("Sydney: %v", l)
	}
	if len(db.Find("XAAA", ref)) != 1 || len(db.Find("MINE", ref)) != 1 {
		t.Fatal("lost what the files don't have")
	}
	if db.FindKind("SY", VOR, ref)[0] != vor {
		t.Fatal("the same VOR has a new pointer")
	}
	if db.SpellNFind("XAA") == nil || db.Step(vor, 1) == nil {
		t.Fatal("the new lists are not sorted")
	}
}

// A procedure source that is off leaves its fallback's.
func TestProcDBSwitch(t *testing.T) {
	apt := func(id, proc string) *AirportProcs {
		ap := NewAirportProcs(&Waypoint{Ident: id, Kind: Airport}, 0, nil)
		ap.Add(&Procedure{Kind: Approach, Name: proc})
		return ap
	}
	files := &ProcDB{airports: map[string]*AirportProcs{"XAAA": apt("XAAA", "file")}}
	on, epoch, asked := true, uint64(0), 0
	db := NewFetchProcDB(func(id string) (func() *AirportProcs, error) {
		asked++
		return func() *AirportProcs { return apt(id, "sim") }, nil
	}, time.Second, files)
	db.SetSwitch(func() bool { return on }, func() uint64 { return epoch })
	name := func() string {
		if ap := db.Airport("XAAA"); ap != nil {
			return ap.Approaches[0].Name
		}
		return ""
	}
	if name() != "sim" {
		t.Fatal(name())
	}
	on = false
	if name() != "file" {
		t.Fatal(name())
	}
	if ap, ok := db.Known("XAAA"); !ok || ap.Approaches[0].Name != "file" {
		t.Fatal("Known differs")
	}
	files.SetSwitch(func() bool { return false }, nil)
	if ap, ok := db.Known("XAAA"); !ok || ap != nil || name() != "" {
		t.Fatal("both are off")
	}
	on = true
	if name(); asked != 1 {
		t.Fatal("asked again with no reason")
	}
	epoch++
	if name(); asked != 2 {
		t.Fatal("not asked again after a change")
	}
}
