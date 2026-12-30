package gfc600

import (
	"testing"
	"time"
)

// A standby loses no mode by what it senses, and a mode change of the GFC
// that flies flashes on it; one that joins shows the modes without a flash.
func TestStandbyShowsTheGFCThatFlies(t *testing.T) {
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	in := Inputs{Now: now, AttOK: true, AirOK: true, Alt: 3000, IAS: 120, TAS: 125, Standby: true}
	b := New(DefaultConfig())
	b.Step(in)
	s := Settings{AP: true, FD: true, Lat: ROL, Vert: ALTS, AltsTarget: 3000, AltsVS: 500, VertFlashes: 2}
	b.LoadSettings(s)
	if st := b.Step(in).State; !st.AP || st.VertFlash {
		t.Fatalf("joined: %+v, want AP on and nothing flashing", st)
	}
	s.Vert, s.AltRef, s.VertFlashes = ALT, 3000, 3
	b.LoadSettings(s)
	if st := b.Step(in).State; st.VertActive != ALT || !st.VertFlash || st.LatFlash {
		t.Fatalf("captured: %+v, want ALT flashing", st)
	}
	in.AttOK, in.AirOK = false, false
	for i := 0; i < 100; i++ {
		in.Now = in.Now.Add(100 * time.Millisecond)
		b.Step(in)
	}
	if got := b.Settings(); got != s {
		t.Fatalf("with no sensors %+v, want %+v", got, s)
	}
}
