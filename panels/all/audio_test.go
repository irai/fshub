package all

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/gma340"
	"github.com/irai/fshub/panels/sim/simtest"
)

// The audio panel on the in-process bus: what the pilot selects reaches the
// simulator once, what the simulator does shows on the panels, and nothing
// loops.

type gmaPanel struct {
	*gma340.Panel
	in  *bus.Instance
	key string
}

func addGMA(in *bus.Instance, key string) gmaPanel {
	p := gma340.New()
	in.AddPanel(key, p)
	return gmaPanel{p, in, key}
}

func (g gmaPanel) port() bus.Port { _, p, _ := g.in.Panel(g.key); return p }

// cmd is the AUDIO_CMD the panel sends.
func (g gmaPanel) cmd() labels.AudioCmdRec {
	p := g.port()
	if p == nil {
		return labels.AudioCmdRec{}
	}
	s, _ := p.Latest(labels.AudioCmd, p.Addr())
	return labels.DecodeAudioCmd(s.Rec)
}

func (g gmaPanel) ready() bool {
	p := g.port()
	return p != nil && p.Addr() != 0 && g.cmd().Mic != 0 && primary(p, avsys.AUDIO, 1) != 0
}

func audioOf(f *simtest.FakeSim) fs.AudioState { a, _ := f.Audio(); return a }

func TestAudioMicAndListen(t *testing.T) { synctest.Test(t, testAudioMicAndListen) }

func testAudioMicAndListen(t *testing.T) {
	r := newRig(t, 2)
	g := addGMA(r.ins[1], "gma")
	waitFor(t, "the audio panel drives AUDIO 1", 10*time.Second, g.ready)
	if n := countSets(r.sim, "audio"); n != 0 {
		t.Fatalf("a panel that only started wrote to the simulator: %v", r.sim.SetsCopy())
	}

	// COM 2 added with its audio key, then the MIC there and back: COM 2
	// stays on (PG 4)
	g.Key("COM2", false)
	waitFor(t, "COM 2 is heard", 3*time.Second, func() bool { return audioOf(r.sim).Listen == fs.AudioCOM1|fs.AudioCOM2 })
	g.Key("COM2MIC", false)
	waitFor(t, "the pilot talks on COM 2 alone", 3*time.Second, func() bool {
		a := audioOf(r.sim)
		return a.Transmitter == 2 && a.Listen == fs.AudioCOM2
	})
	time.Sleep(avsys.SettleTime + time.Second)
	g.Key("COM1MIC", false)
	waitFor(t, "the pilot talks on COM 1 and hears both", 3*time.Second, func() bool {
		a := audioOf(r.sim)
		return a.Transmitter == 1 && a.Listen == fs.AudioCOM1|fs.AudioCOM2
	})
	n := countSets(r.sim, "audio")
	time.Sleep(avsys.SettleTime + 3*time.Second)
	if m := countSets(r.sim, "audio"); m != n {
		t.Fatalf("the writes did not stop: %v", r.sim.SetsCopy())
	}
	if m := countSets(r.sim, "audio mic"); m != 2 {
		t.Fatalf("%d transmitter writes for two MIC presses: %v", m, r.sim.SetsCopy())
	}

	// COM 3 is no radio of the simulator: the light moves, the simulator
	// keeps its radio, and nothing takes the light back
	g.Key("COM3MIC", false)
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if a := audioOf(r.sim); a.Transmitter != 1 || a.Listen&fs.AudioCOM1 == 0 || g.cmd().Mic != 3 {
		t.Fatalf("on COM 3: simulator %+v, panel %+v", a, g.cmd())
	}
}

// A change made in the simulator's cockpit shows on the panel and is not
// written back.
func TestAudioFollowsTheSimulator(t *testing.T) { synctest.Test(t, testAudioFollowsTheSimulator) }

func testAudioFollowsTheSimulator(t *testing.T) {
	r := newRig(t, 2)
	g := addGMA(r.ins[1], "gma")
	waitFor(t, "the audio panel drives AUDIO 1", 10*time.Second, g.ready)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.Aud.Transmitter, f.Aud.Listen, f.Aud.SensHigh = 2, fs.AudioCOM2|fs.AudioNAV1, true
	})
	waitFor(t, "the panel follows", 5*time.Second, func() bool {
		c := g.cmd()
		return c.Mic == 2 && c.Listen&labels.ListenNAV1 != 0 && c.Listen&labels.ListenCOM1 == 0 && c.Switches&labels.AudioSensHigh != 0
	})
	time.Sleep(2 * time.Second)
	if n := countSets(r.sim, "audio"); n != 0 {
		t.Fatalf("a change made in the simulator was written back: %v", r.sim.SetsCopy())
	}
}

// Two audio panels are one system: they show the same, and the second takes
// over when the first stops.
func TestTwoAudioPanels(t *testing.T) { synctest.Test(t, testTwoAudioPanels) }

func testTwoAudioPanels(t *testing.T) {
	r := newRig(t, 3)
	a := addGMA(r.ins[1], "gma")
	waitFor(t, "the first drives AUDIO 1", 10*time.Second, a.ready)
	b := addGMA(r.ins[2], "gma")
	waitFor(t, "the second has the state", 10*time.Second, b.ready)

	b.Key("CREW", false)
	b.Key("COM2MIC", false)
	waitFor(t, "the first shows the second's keys", 3*time.Second, func() bool { c := a.cmd(); return c.Mic == 2 && c.ICS == labels.ICSCrew })
	waitFor(t, "the simulator has COM 2", 3*time.Second, func() bool { return audioOf(r.sim).Transmitter == 2 })
	if n := countSets(r.sim, "audio mic"); n != 1 {
		t.Fatalf("%d transmitter writes for one press: %v", n, r.sim.SetsCopy())
	}
	addr := b.port().Addr()
	r.ins[1].RemovePanel("gma")
	waitFor(t, "the second takes over", 8*time.Second, func() bool { return primary(b.port(), avsys.AUDIO, 1) == addr })
	b.Key("COM1MIC", false)
	waitFor(t, "the simulator has COM 1", 3*time.Second, func() bool { return audioOf(r.sim).Transmitter == 1 })
}

// MKR pressed over a marker mutes the tone until the signal ends; the
// marker stays selected throughout (PG 8).
func TestMarkerMute(t *testing.T) { synctest.Test(t, testMarkerMute) }

func testMarkerMute(t *testing.T) {
	r := newRig(t, 2)
	g := addGMA(r.ins[1], "gma")
	waitFor(t, "the audio panel drives AUDIO 1", 10*time.Second, g.ready)
	marker := func() bool { return audioOf(r.sim).Listen&fs.AudioMarker != 0 }
	g.Key("MKR", false)
	waitFor(t, "the marker is heard", 3*time.Second, marker)
	time.Sleep(avsys.SettleTime + time.Second)

	r.sim.Update(func(f *simtest.FakeSim) { f.Aud.Outer = true })
	time.Sleep(time.Second)
	g.Key("MKR", false)
	waitFor(t, "the marker is muted", 3*time.Second, func() bool { return !marker() })
	for i := 0; i < 80; i++ { // past the settle time: the light stays on
		time.Sleep(100 * time.Millisecond)
		if g.cmd().Listen&labels.ListenMKR == 0 {
			t.Fatalf("the marker light went out while muted, after %d ms", i*100)
		}
		if marker() {
			t.Fatal("the mute ended before the signal")
		}
	}
	r.sim.Update(func(f *simtest.FakeSim) { f.Aud.Outer = false })
	waitFor(t, "the mute ends with the signal", 5*time.Second, marker)
	n := countSets(r.sim, "audio listen MKR")
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if g.cmd().Listen&labels.ListenMKR == 0 {
			t.Fatal("the marker light went out after the mute")
		}
	}
	if m := countSets(r.sim, "audio listen MKR"); m != n || n != 3 {
		t.Fatalf("%d marker writes, then %d; want 3 (on, muted, on): %v", n, m, r.sim.SetsCopy())
	}
}

// Off puts the pilot on COM 1 alone (PG 4). Switched on again, the panel has
// the selection it had.
func TestAudioPower(t *testing.T) { synctest.Test(t, testAudioPower) }

func testAudioPower(t *testing.T) {
	r := newRig(t, 2)
	g := addGMA(r.ins[1], "gma")
	waitFor(t, "the audio panel drives AUDIO 1", 10*time.Second, g.ready)
	g.Key("COM2MIC", false)
	g.Key("NAV1", false)
	both := fs.AudioCOM2 | fs.AudioNAV1
	waitFor(t, "COM 2 and NAV 1", 3*time.Second, func() bool { a := audioOf(r.sim); return a.Transmitter == 2 && a.Listen == both })
	g.Knob(gma340.KnobPilotVol, -100)
	waitFor(t, "off is COM 1 alone", 3*time.Second, func() bool { a := audioOf(r.sim); return a.Transmitter == 1 && a.Listen == fs.AudioCOM1 })
	g.Key("COM2MIC", false) // dead without power
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if a := audioOf(r.sim); a.Transmitter != 1 {
		t.Fatal("a key worked with the power off")
	}
	g.Knob(gma340.KnobPilotVol, 5)
	waitFor(t, "on again as it was", 3*time.Second, func() bool { a := audioOf(r.sim); return a.Transmitter == 2 && a.Listen == both })
}

// The usual home setup: one PC, with the panel on the gateway itself.
func TestAudioPanelOnTheGateway(t *testing.T) { synctest.Test(t, testAudioPanelOnTheGateway) }

func testAudioPanelOnTheGateway(t *testing.T) {
	ins, _, plane := demoRig(t, 1)
	g := addGMA(ins[0], "gma")
	waitFor(t, "the audio panel drives AUDIO 1", 10*time.Second, g.ready)
	g.Key("COM2MIC", false)
	time.Sleep(avsys.SettleTime + time.Second)
	if name := plane().GetRadio().ComName; name != "COM2" || g.cmd().Mic != 2 {
		t.Fatalf("the aircraft talks on %s, the panel shows MIC %d; want COM 2 on both", name, g.cmd().Mic)
	}
}

// The demo aircraft takes a MIC change, and COM_NAV names the new radio.
func TestAudioOnTheDemoAircraft(t *testing.T) { synctest.Test(t, testAudioOnTheDemoAircraft) }

func testAudioOnTheDemoAircraft(t *testing.T) {
	ins, _, plane := demoRig(t, 2)
	g := addGMA(ins[1], "gma")
	waitFor(t, "the audio panel drives AUDIO 1", 10*time.Second, g.ready)
	g.Key("COM2MIC", false)
	waitFor(t, "the aircraft talks on COM 2", 3*time.Second, func() bool { return plane().GetRadio().ComName == "COM2" })

	// a COM 1/2 key on a panel that is no audio panel: the audio panel
	// follows
	u := addUnits(ins[1], "switches")
	u.ctl.Set("COM_RADIO_ACTIVE_TOGGLE", 0, 1)
	waitFor(t, "the audio panel follows the toggle", 5*time.Second, func() bool { return g.cmd().Mic == 1 && plane().GetRadio().ComName == "COM1" })
}
