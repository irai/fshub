package navdb

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetchProcDB(t *testing.T) {
	var calls, builds atomic.Int32
	release := make(chan struct{})
	fetch := func(ident string) (func() *AirportProcs, error) {
		calls.Add(1)
		switch ident {
		case "SLOW":
			<-release
		case "NONE":
			return nil, nil
		case "FAIL":
			return nil, errors.New("sim not ready")
		}
		return func() *AirportProcs {
			builds.Add(1)
			ap := NewAirportProcs(&Waypoint{Ident: ident}, 0, nil)
			ap.Add(&Procedure{Kind: Approach, Name: "RNAV 04"})
			return ap
		}, nil
	}
	fallback := &ProcDB{airports: map[string]*AirportProcs{"NONE": {Airport: &Waypoint{Ident: "NONE"}, Approaches: []*Procedure{{Name: "CIFP"}}}}}
	db := NewFetchProcDB(fetch, 200*time.Millisecond, fallback)

	ap := db.Airport("yxmp")
	if ap == nil || len(ap.Approaches) != 1 || ap.Approaches[0].Airport.Ident != "YXMP" {
		t.Fatalf("fetched airport %+v", ap)
	}
	if db.Airport("YXMP") != ap || calls.Load() != 1 || builds.Load() != 1 {
		t.Fatalf("not cached: calls %d builds %d", calls.Load(), builds.Load())
	}

	// unknown to the simulator: the fallback answers
	if ap := db.Airport("NONE"); ap == nil || ap.Approaches[0].Name != "CIFP" {
		t.Fatalf("fallback %+v", ap)
	}

	// slow: Airport gives up after the wait, the answer is used once it arrives
	start := time.Now()
	if ap := db.Airport("SLOW"); ap != nil {
		t.Fatalf("slow airport answered early: %+v", ap)
	}
	if d := time.Since(start); d < 150*time.Millisecond || d > time.Second {
		t.Fatalf("waited %v", d)
	}
	close(release)
	time.Sleep(50 * time.Millisecond)
	if ap := db.Airport("SLOW"); ap == nil {
		t.Fatal("slow airport not available after its fetch finished")
	}

	// a failure is not retried at once
	db.Airport("FAIL")
	n := calls.Load()
	db.Airport("FAIL")
	if calls.Load() != n {
		t.Fatal("failed fetch retried immediately")
	}

	// prefetch starts a fetch without waiting
	db.Prefetch("PRE")
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != n+1 {
		t.Fatalf("prefetch did not fetch (calls %d)", calls.Load())
	}
	if db.Len() != 2 { // YXMP, SLOW (PRE not built until used)
		t.Fatalf("Len %d", db.Len())
	}
}
