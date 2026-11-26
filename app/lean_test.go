package app

import (
	"context"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/adapters/realsimgear"
)

// A bezel plugged in with no matching panel open anywhere starts one on its
// host; with one already running it starts nothing.
func TestBezelStartsItsPanel(t *testing.T) {
	old := panelWait
	panelWait = 0
	t.Cleanup(func() { panelWait = old })
	a := newTestApp(t, bus.NewMemStore(), false)
	m := realsimgear.Models["RealSimGear-GNS530"]
	if m.Panel == "" {
		t.Fatal("the GNS 530 bezel model names no panel")
	}
	a.ensurePanelFor(context.Background(), m)
	if a.keyOfType(m.Panel) == "" {
		t.Fatalf("no %s started for the bezel: %v", m.Panel, a.Instance.LocalKeys())
	}
	waitFor(t, "the GNS on the bus", func() bool {
		for _, p := range a.Instance.Directory().List() {
			if p.Desc != nil && p.Desc.HasCap(m.Cap) {
				return true
			}
		}
		return false
	})
	a.ensurePanelFor(context.Background(), m)
	time.Sleep(50 * time.Millisecond)
	if n := len(a.keysOfType(m.Panel)); n != 1 {
		t.Fatalf("%d GNS panels after a second bezel check, want 1", n)
	}
}
