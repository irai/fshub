package cockpit

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
)

func TestProfileDefaults(t *testing.T) {
	var p Profile
	if !p.SharesPlan("garmin", "GTN#1", "GNS#2") {
		t.Error("default: navigators share their plan")
	}
	if p.ComIndex("GTN#2") != 1 || p.NavIndex("GNS#1") != 1 || p.SensorUnit("GDU#1", "ahrs") != 0 {
		t.Error("default radios and sensors")
	}
	if _, ok := p.NavSource(1); ok {
		t.Error("default nav source set")
	}
}

func TestProfileApply(t *testing.T) {
	var p Profile
	for _, e := range []Edit{
		{Op: "group", Group: "garmin", Mode: Independent},
		{Op: "navsource", HSI: 1, Panel: "GNS#2", VLOC: true},
		{Op: "sensor", Panel: "GDU#2", Role: "ahrs", Unit: 2},
		{Op: "radio", Panel: "GTN#2", Com: 2, Nav: 2},
		{Op: "navsource", HSI: 1, Panel: "GTN#1"}, // replaces
	} {
		if err := p.Apply(e); err != nil {
			t.Fatalf("%+v: %v", e, err)
		}
	}
	if p.SharesPlan("garmin", "GTN#1", "GTN#2") {
		t.Error("independent group shares plans")
	}
	if ns, _ := p.NavSource(1); ns.Panel != "GTN#1" || ns.VLOC || len(p.NavSources) != 1 {
		t.Errorf("nav source %+v", p.NavSources)
	}
	if p.SensorUnit("GDU#2", "ahrs") != 2 || p.ComIndex("GTN#2") != 2 || p.NavIndex("GTN#2") != 2 {
		t.Errorf("profile %+v", p)
	}
	p.Apply(Edit{Op: "sensor", Panel: "GDU#2", Role: "ahrs", Unit: 0})
	if p.SensorUnit("GDU#2", "ahrs") != 0 {
		t.Error("unit 0 did not clear the binding")
	}
	for _, bad := range []Edit{{Op: "nope"}, {Op: "group", Group: "garmin", Mode: "both"}, {Op: "radio", Panel: "X", Com: 3}, {Op: "navsource"}} {
		if p.Apply(bad) == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	// members limit sharing to the listed panels
	p.Apply(Edit{Op: "group", Group: "garmin", Mode: Shared, Members: []string{"GTN#1", "GTN#2"}})
	if !p.SharesPlan("garmin", "GTN#1", "GTN#2") || p.SharesPlan("garmin", "GTN#1", "GNS#3") {
		t.Error("group members")
	}
}

// A service is not set until someone switches it; off is kept, so it is
// told apart from never set.
func TestProfileServices(t *testing.T) {
	var p Profile
	if _, set := p.Service("adapter.efbout"); set {
		t.Error("a service set by default")
	}
	for _, want := range []bool{true, false} {
		if err := p.Apply(Edit{Op: "service", Service: "adapter.efbout", On: want}); err != nil {
			t.Fatal(err)
		}
		q, err := Decode(p.Encode())
		if on, set := q.Service("adapter.efbout"); err != nil || !set || on != want || len(q.Services) != 1 {
			t.Errorf("switched to %t: %+v %v", want, q.Services, err)
		}
	}
	if p.Apply(Edit{Op: "service"}) == nil {
		t.Error("a service with no type accepted")
	}
}

// An edit on one instance reaches the others; a restarted instance comes
// back with the newest profile from its store and from the bus.
func TestProfileReplicates(t *testing.T) { synctest.Test(t, testProfileReplicates) }

func testProfileReplicates(t *testing.T) {
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	stores := []bus.Store{bus.NewMemStore(), bus.NewMemStore(), bus.NewMemStore()}
	var cps []*Panel
	var cancels []context.CancelFunc
	var stopped []chan struct{}
	start := func(i int) {
		in, _ := bus.New(bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Store: stores[i], Timing: bus.FastTiming(), Logger: quiet})
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		done := make(chan struct{})
		go func() { in.Run(ctx); close(done) }()
		cp := New(stores[i])
		in.AddPanel("cockpit", cp)
		cps[i], cancels[i], stopped[i] = cp, cancel, done
	}
	cps, cancels, stopped = make([]*Panel, 3), make([]context.CancelFunc, 3), make([]chan struct{}, 3)
	for i := 0; i < 3; i++ {
		start(i)
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatal("timed out: " + what)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	// the edit goes in as soon as instance 0's cockpit panel runs
	wait("edit accepted", func() bool { return cps[0].Edit(Edit{Op: "group", Group: "garmin", Mode: Independent}) == nil })
	for i := 1; i < 3; i++ {
		wait(fmt.Sprintf("instance %d adopts the edit", i), func() bool { return cps[i].Profile().Group("garmin").Mode == Independent })
	}
	// instance 2 goes away; an edit is made meanwhile; it comes back
	cancels[2]()
	<-stopped[2] // a restart is a new process: the old one has let go of its transport
	if err := cps[1].Edit(Edit{Op: "navsource", HSI: 1, Panel: "GTN#1"}); err != nil {
		t.Fatal(err)
	}
	start(2)
	if cps[2].Profile().Group("garmin").Mode != Independent {
		t.Fatal("restarted instance lost its saved profile")
	}
	wait("restarted instance catches up", func() bool {
		ns, ok := cps[2].Profile().NavSource(1)
		return ok && ns.Panel == "GTN#1"
	})
	if r0, r2 := cps[0].Profile().Rev, cps[2].Profile().Rev; r0 != r2 {
		t.Errorf("revisions differ: %+v %+v", r0, r2)
	}
}
