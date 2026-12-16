package gi275

import (
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/sim/simtest"
)

// The crew profile keeps the crew's settings across a restart, except the
// Vspeed values and the minimums, which return to their defaults (PG pp.
// 20, 42, 61).
func TestCrewProfile(t *testing.T) {
	store := bus.NewMemStore()
	open := func() *Panel {
		bp, err := panels.New(Type, panels.Config{Options: map[string]string{"key": "gi"}, Store: store})
		if err != nil {
			t.Fatal(err)
		}
		return bp.(*Panel)
	}
	p := open()
	p.edit(func(s *settings) {
		s.misc, s.hPa, s.mapOrient, s.vsOn[1] = "GS", true, orientTrack, false
		s.vsKt[0], s.minOn, s.minFt = 99, true, 1200
		s.sync.Baro = false
	})
	p.set.page = pageMap
	p.turnRange(p.snapshot(), 1) // 10 NM to the next range in
	rng := p.set.mapRange

	q := open()
	s := q.set
	if s.misc != "GS" || !s.hPa || s.mapOrient != orientTrack || s.vsOn[1] || s.mapRange != rng || s.sync.Baro {
		t.Errorf("after a restart: misc %q hPa %v orient %q Vx %v range %v sync %v", s.misc, s.hPa, s.mapOrient, s.vsOn[1], s.mapRange, s.sync)
	}
	if s.vsKt[0] != 0 || s.minOn || s.minFt != defaultSettings.minFt {
		t.Errorf("Vspeeds and minimums kept: %v %v %v", s.vsKt, s.minOn, s.minFt)
	}
	if s.page != defaultInstall.startPage() {
		t.Errorf("page %q kept", s.page)
	}
	// another panel has its own profile
	other, _ := panels.New(Type, panels.Config{Options: map[string]string{"key": "gi2"}, Store: store})
	if other.(*Panel).set.misc != defaultSettings.misc {
		t.Error("a second unit took the first's profile")
	}
	// a damaged profile is ignored
	store.Set(profileKey("gi"), "{")
	if open().set.misc != defaultSettings.misc {
		t.Error("a damaged profile was used")
	}
}

// One hectopascal is about 27 ft near sea level.
func TestRebaro(t *testing.T) {
	if d := rebaro(1000, 1013, 1014) - 1000; math.Abs(d-27.3) > 0.5 {
		t.Errorf("1 hPa: %v ft", d)
	}
	if rebaro(5000, 1009, 1009) != 5000 {
		t.Error("same setting moved the altitude")
	}
}

// Standby SYNC: with BARO off a standby keeps its own setting and the
// simulator's stays; with CDI Source off its own CDI source (PG p. 55).
func TestStandbySync(t *testing.T) { synctest.Test(t, testStandbySync) }

func testStandbySync(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) { f.CI.BaroSettingMB = 1009 })
	p := newOnADI() // the Small knob sets BARO
	r.ins[1].AddPanel("gi", p)
	waitFor(t, "the display sees the simulator", 5*time.Second, func() bool {
		st := p.snapshot()
		return st.airOK && st.baroMB == 1009
	})
	alt := p.snapshot().air.AltIndFt
	p.setMenu("standbysync")
	p.Key("PUSH", false) // BARO off
	if p.set.sync.Baro || p.set.ownBaro != 1009 {
		t.Fatalf("BARO sync %v, own %v", p.set.sync.Baro, p.set.ownBaro)
	}
	p.setMenu("")
	p.Knob("SMALL", 3)
	st := p.snapshot()
	if st.baroMB != 1012 {
		t.Errorf("own setting %v, want 1012", st.baroMB)
	}
	if d := float64(st.air.AltIndFt - alt); d < 75 || d > 90 {
		t.Errorf("altitude on the own setting moved %v ft, want about 82", d)
	}
	time.Sleep(3 * time.Second)
	if s := sets(r.fake.SetsCopy()); strings.Contains(s, "BARO") {
		t.Errorf("the simulator's setting changed: %q", s)
	}
	// on again: the system's setting
	p.setMenu("standbysync")
	p.Key("PUSH", false)
	p.setMenu("")
	if st := p.snapshot(); st.baroMB != 1009 {
		t.Errorf("sync on: setting %v, want the system's 1009", st.baroMB)
	}

	// CDI Source off: the unit's own choice, no command to the sim panel
	p.setMenu("standbysync")
	p.Knob("LARGE", 1)
	p.Key("PUSH", false)
	if p.set.sync.CDI {
		t.Fatal("CDI Source sync still on")
	}
	p.selectCDI(p.snapshot(), cdiChoice{ok: true, src: 7, vloc: true})
	if st := p.snapshot(); !st.cdi.VLOC || st.cdi.Src != 7 {
		t.Errorf("own CDI source: %+v", st.cdi)
	}

	// started with BARO sync off (the crew profile): the setting found is
	// the unit's own
	p2 := New()
	p2.set.sync.Baro = false
	r.ins[1].AddPanel("gi2", p2)
	waitFor(t, "the restarted unit's own setting", 5*time.Second, func() bool {
		st := p2.snapshot()
		return st.localBaro() && st.baroMB == 1009
	})

	// a primary ADI has no Standby SYNC
	pr := NewWith(installFrom(map[string]string{"unit": "primary"}))
	if it := pages["sync"][0]; it.off == nil || !it.off(pr.snapshot()) {
		t.Error("Standby SYNC available on a primary")
	}
}
