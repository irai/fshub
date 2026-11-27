//go:build integration

package msfs

// Live tests against a running MSFS 2020 or 2024 (docs/network-architecture.md,
// "Testing with MSFS"). They restore what they change and never move the
// aircraft. Run with a flight loaded (not the main menu):
//
//	go test -tags integration -count=1 ./msfs/ ./panels/sim/

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs/bridge"
)

// live connects to MSFS and starts its dispatch loop, or skips the test.
func live(t *testing.T) *FS2020 {
	t.Helper()
	h, err := NewFS2020()
	if err != nil {
		t.Skipf("MSFS not running: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ListenAndServe()
	}()
	t.Cleanup(func() {
		h.Close()
		<-done
	})
	return h
}

// waitFor polls cond until it is true or the time is up.
func waitFor(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestLiveConnect(t *testing.T) {
	h := live(t)
	if n := h.Name(); n != "FS2020" && n != "FS2024" {
		t.Errorf("Name() = %q, want FS2020 or FS2024", n)
	}
}

// TestLiveDataGroups checks that every data group fshub asks for arrives.
// Groups sent on change only (gear, flight plan) may stay quiet on a
// parked aircraft, so only the ones that always change or are sent once
// at start are required.
func TestLiveDataGroups(t *testing.T) {
	h := live(t)
	required := []string{"core", "aircraft", "engine", "radio", "autopilot", "weather", "navigation"}
	waitFor(t, 5*time.Second, "data groups", func() bool {
		st := h.LinkStats()
		for _, g := range required {
			if st.Groups[g] == 0 {
				return false
			}
		}
		return true
	})
	st := h.LinkStats()
	t.Logf("link: rx %d msgs %d B, tx %d msgs %d B, groups %v", st.RxMsgs, st.RxBytes, st.TxMsgs, st.TxBytes, st.Groups)
	if ci := h.GetCoreInstruments(); ci.Latitude == 0 && ci.Longitude == 0 {
		t.Error("no aircraft position")
	}
}

// khz parses "121.500" into kHz.
func khz(s string) int {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int(f*1000 + 0.5)
}

func TestLiveWriteReadBack(t *testing.T) {
	h := live(t)
	waitFor(t, 5*time.Second, "radio and autopilot data", func() bool {
		st := h.LinkStats()
		return st.Groups["radio"] > 0 && st.Groups["autopilot"] > 0
	})

	t.Run("COM1 standby", func(t *testing.T) {
		old := khz(h.GetRadio().Com1StandbyFreq)
		if old == 0 {
			t.Skip("no COM1 standby frequency")
		}
		want := 122800
		if old == want {
			want = 123450
		}
		if err := h.FSSet(fs.ComRadioStandbySet, 1, float32(want)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "COM1 standby "+strconv.Itoa(want), func() bool { return khz(h.GetRadio().Com1StandbyFreq) == want })
		if err := h.FSSet(fs.ComRadioStandbySet, 1, float32(old)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "COM1 standby restored", func() bool { return khz(h.GetRadio().Com1StandbyFreq) == old })
	})

	t.Run("NAV1 course", func(t *testing.T) {
		// NAV OBS:1 as read, whatever drives the HSI (racy read: test only)
		obs := func() float64 { return math.Round(h.navigationRaw.navObs1) }
		old := obs()
		want := float32(math.Mod(old+15, 360))
		if err := h.FSSet(fs.NavObs, 1, want); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "NAV1 OBS", func() bool { return obs() == float64(want) })
		h.FSSet(fs.NavObs, 1, float32(math.Round(old)))
	})

	t.Run("AP altitude and vertical speed", func(t *testing.T) {
		old := h.GetAutopilot().AltitudeLock
		want := uint32(4500)
		if old == want {
			want = 5500
		}
		if err := h.FSSet(fs.AutopilotAltitude, 0, float32(want)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "AP altitude "+strconv.Itoa(int(want)), func() bool { return h.GetAutopilot().AltitudeLock == want })
		h.FSSet(fs.AutopilotAltitude, 0, float32(old))
		oldVS := h.GetAutopilot().VerticalHoldLock
		if err := h.FSSet(fs.AutopilotVerticalSpeed, 0, -700); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "AP vertical speed -700", func() bool { return h.GetAutopilot().VerticalHoldLock == -700 })
		h.FSSet(fs.AutopilotVerticalSpeed, 0, float32(oldVS))
	})

	t.Run("heading bug", func(t *testing.T) {
		old := h.GetAutopilot().HeadingLock
		want := (old + 90) % 360
		if err := h.FSSet(fs.InstrumentHeadingBug, 0, float32(want)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "heading bug "+strconv.Itoa(int(want)), func() bool { return h.GetAutopilot().HeadingLock == want })
		if err := h.FSSet(fs.InstrumentHeadingBug, 0, float32(old)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "heading bug restored", func() bool { return h.GetAutopilot().HeadingLock == old })
	})
}

func TestLiveFacilities(t *testing.T) {
	h := live(t)
	a, err := h.AirportFacility("KSEA", 10*time.Second)
	if err != nil {
		t.Fatalf("airport KSEA: %v", err)
	}
	if len(a.Runways) == 0 {
		t.Error("KSEA has no runways")
	}
	if _, err := h.NavaidFacility("SEA", "K1", 10*time.Second); err != nil {
		t.Errorf("navaid SEA: %v", err)
	}
	if h.Name() == "FS2024" {
		list, err := h.AllAirports(time.Minute)
		if err != nil {
			t.Fatalf("airport list: %v", err)
		}
		if len(list) < 10000 {
			t.Errorf("airport list has %d airports, want many more", len(list))
		}
	}
}

func TestLiveCalc(t *testing.T) {
	h := live(t)
	// the bridge says hello within a second or two of connecting
	time.Sleep(3 * time.Second)
	if _, ok := h.BridgeHello(); !ok {
		t.Skip("fshub bridge not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	v, err := h.EvalCalc(ctx, "(A:PLANE ALTITUDE, feet)", bridge.CalcNumber)
	if errors.Is(err, ErrCalcUnsupported) {
		t.Skip("bridge too old for calculator code")
	}
	if err != nil {
		t.Fatal(err)
	}
	if v.Number == 0 {
		t.Error("altitude 0 from calculator code")
	}
	got := make(chan bridge.CalcValue, 1)
	id, err := h.WatchCalc("(A:PLANE ALTITUDE, feet)", bridge.CalcNumber, 1, func(v bridge.CalcValue) {
		select {
		case got <- v:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = id
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Error("no value from a calculator watch")
	}
}
