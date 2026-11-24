package gnc355

import (
	"testing"
	"time"
)

func TestTuneSteps(t *testing.T) {
	for _, tc := range []struct {
		from, to     int
		whole, fract int
	}{
		{122750, 122750, 0, 0},
		{118000, 121500, 3, 20},
		{122750, 121900, -1, 6},
		{118000, 118975, 0, -1}, // the short way round the MHz
		{124975, 125000, 1, 1},
	} {
		w, f := tuneSteps(tc.from, tc.to)
		if w != tc.whole || f != tc.fract {
			t.Errorf("%d -> %d: %d MHz %d steps, want %d %d", tc.from, tc.to, w, f, tc.whole, tc.fract)
		}
	}
}

// TestTuner: steps are sent once, the tuner waits for the simulator, then
// corrects, and stops once the simulator shows the target.
func TestTuner(t *testing.T) {
	var tr tuner
	sent := map[string]int{}
	inc := func(name string, n int) { sent[name] += n }
	now := time.Now()
	tr.set(121500)
	tr.tick(now, 118000, inc)
	if sent["COM_RADIO_FREQ_WHOLE"] != 3 || sent["COM_RADIO_FREQ_FRACT"] != 20 {
		t.Fatalf("first round %v", sent)
	}
	tr.tick(now.Add(100*time.Millisecond), 118000, inc) // simulator not caught up
	if sent["COM_RADIO_FREQ_WHOLE"] != 3 {
		t.Fatalf("sent again while waiting: %v", sent)
	}
	// the simulator applied the MHz but lost a fraction step
	tr.tick(now.Add(time.Second), 121475, inc)
	if sent["COM_RADIO_FREQ_FRACT"] != 21 {
		t.Fatalf("correction %v", sent)
	}
	tr.tick(now.Add(2*time.Second), 121500, inc)
	if tr.target != 0 {
		t.Fatal("tuner still busy at the target")
	}
}
