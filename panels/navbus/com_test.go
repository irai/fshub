package navbus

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

// TestTunerGrace: after a direct set the tuner sends no steps during the
// grace period, and none at all once the simulator shows the frequency.
func TestTunerGrace(t *testing.T) {
	var tr tuner
	steps := 0
	inc := func(string, int) { steps++ }
	now := time.Now()
	tr.setAfter(119900, now.Add(tunerGrace))
	tr.tick(now.Add(500*time.Millisecond), 122750, inc, "test")
	if steps != 0 {
		t.Fatal("stepped during the grace period")
	}
	tr.tick(now.Add(tunerGrace+time.Millisecond), 119900, inc, "test")
	if steps != 0 || tr.target != 0 {
		t.Fatalf("stepped (%d) or still busy after the direct set worked", steps)
	}
	// a simulator that ignored the set: stepping starts after the grace
	tr.setAfter(119900, now.Add(tunerGrace))
	tr.tick(now.Add(tunerGrace+time.Millisecond), 122750, inc, "test")
	if steps == 0 {
		t.Fatal("no fallback steps")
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
	tr.tick(now, 118000, inc, "test")
	if sent["COM_RADIO_FREQ_WHOLE"] != 3 || sent["COM_RADIO_FREQ_FRACT"] != 20 {
		t.Fatalf("first round %v", sent)
	}
	tr.tick(now.Add(100*time.Millisecond), 118000, inc, "test") // simulator not caught up
	if sent["COM_RADIO_FREQ_WHOLE"] != 3 {
		t.Fatalf("sent again while waiting: %v", sent)
	}
	// the simulator applied the MHz but lost a fraction step
	tr.tick(now.Add(time.Second), 121475, inc, "test")
	if sent["COM_RADIO_FREQ_FRACT"] != 21 {
		t.Fatalf("correction %v", sent)
	}
	tr.tick(now.Add(2*time.Second), 121500, inc, "test")
	if tr.target != 0 {
		t.Fatal("tuner still busy at the target")
	}
}
