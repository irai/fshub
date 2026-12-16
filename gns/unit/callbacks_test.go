package unit

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/irai/fshub/gns/nav"
)

// Keys arrive on one goroutine and updates on another: each callback a key
// queues runs exactly once. Run it with -race too.
func TestCallbacksRunOnce(t *testing.T) {
	const presses = 2000
	u := newTestUnit(t)
	var calls atomic.Int64
	u.OnSource = func(NavSource) { calls.Add(1) }
	s := u.state
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
				u.Update(s)
			}
		}
	})
	for range presses {
		u.Press(KeyCDI)
	}
	close(done)
	wg.Wait()
	if n := calls.Load(); n != presses {
		t.Errorf("%d callbacks for %d presses", n, presses)
	}
}

// Two callbacks queued by one input both run, in order.
func TestCallbacksQueue(t *testing.T) {
	u := newTestUnit(t)
	var got []string
	u.OnSource = func(NavSource) { got = append(got, "source") }
	u.OnRadios = func(Radios) { got = append(got, "radios") }
	u.Do(func(*nav.Engine) {
		u.setSource(SourceVLOC)
		u.radiosChanged()
	})
	if len(got) != 2 || got[0] != "source" || got[1] != "radios" {
		t.Errorf("callbacks %v, want source then radios", got)
	}
}
