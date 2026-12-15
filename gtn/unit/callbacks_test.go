package unit

import (
	"sync"
	"sync/atomic"
	"testing"
)

// Keys arrive on one goroutine and updates on another: each callback a key
// queues runs exactly once. Run it with -race too.
func TestCallbacksRunOnce(t *testing.T) {
	const holds = 2000
	u := newGNC(t)
	var calls atomic.Int64
	u.SetCOMControl(COMControl{Swap: func() { calls.Add(1) }})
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
	for range holds {
		u.Hold(KeyPush) // flip-flops the COM (PG 2-31)
		u.Press(KeyHome)
	}
	close(done)
	wg.Wait()
	if n := calls.Load(); n != holds {
		t.Errorf("%d callbacks for %d flip-flops", n, holds)
	}
}
