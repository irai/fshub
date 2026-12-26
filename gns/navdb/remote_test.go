package navdb

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// An ident the database lacks is looked up with the Finder: in the
// background while it is spelled, and with a wait when it is entered. The
// waypoints are made up.
func TestFinder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		here := geo.LatLon{Lat: -33.9, Lon: 151}
		db := Demo()
		var calls atomic.Int32
		var down atomic.Bool
		db.SetFinder(func(ident string) ([]*Waypoint, error) {
			calls.Add(1)
			time.Sleep(100 * time.Millisecond)
			if down.Load() {
				return nil, errors.New("no gateway")
			}
			switch ident {
			case "XMQ", "XMQFX":
				return []*Waypoint{{Ident: "XMQFX", Pos: here, Kind: Intersection, Source: SourceSimulator}}, nil
			case "XMQA":
				return []*Waypoint{{Ident: "XMQA", Pos: here, Kind: Airport, Source: SourceSimulator}}, nil
			}
			return nil, nil
		})
		// spelled: nothing at once, the match at a later redraw
		if w := db.SpellNFind("XMQ"); w != nil {
			t.Fatalf("before the answer: %v", w.Ident)
		}
		for i := 0; i < 5; i++ {
			db.SpellNFind("XMQ") // redraws ask once
		}
		time.Sleep(200 * time.Millisecond)
		if w := db.SpellNFind("XMQ"); w == nil || w.Ident != "XMQFX" || calls.Load() != 1 {
			t.Fatalf("after the answer: %v, %d calls", w, calls.Load())
		}
		// entered: waits, also with no procedure source
		l := db.FindOrFetch("XMQA", here, nil)
		if len(l) != 1 || l[0].Kind != Airport || !l[0].Partial {
			t.Fatalf("XMQA: %+v", l)
		}
		// what the database has is not asked for
		n := calls.Load()
		if len(db.FindOrFetch("YSSY", here, nil)) != 1 || db.SpellNFind("YSSY") == nil || calls.Load() != n {
			t.Fatal("asked for an airport the database has")
		}
		// an ident nobody has: asked once, again when the answer is old
		db.FindOrFetch("ZZZZ", here, nil)
		db.FindOrFetch("ZZZZ", here, nil)
		if calls.Load() != n+1 {
			t.Fatalf("an unknown ident: %d calls", calls.Load()-n)
		}
		// a failure is tried again soon
		down.Store(true)
		db.FindOrFetch("XMQFY", here, nil)
		down.Store(false)
		n = calls.Load()
		db.FindOrFetch("XMQFY", here, nil)
		time.Sleep(findRetry)
		db.FindOrFetch("XMQFY", here, nil)
		if calls.Load() != n+1 {
			t.Fatalf("after a failure: %d calls", calls.Load()-n)
		}
		time.Sleep(time.Second)
	})
}
