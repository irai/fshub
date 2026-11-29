package all

import (
	"bufio"
	"encoding/binary"
	"io"
	"math"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/adapters/efbout"
	"github.com/irai/fshub/panels/adapters/fixgw"
	"github.com/irai/fshub/panels/adapters/mobiflight"
	"github.com/irai/fshub/panels/adapters/realsimgear"
	"github.com/irai/fshub/panels/adapters/xplaneudp"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/navbus"
)

func hasSet(r *rig, s string) func() bool {
	return func() bool {
		for _, x := range r.sim.SetsCopy() {
			if x == s {
				return true
			}
		}
		return false
	}
}

// EFB output: XGPS and XATT lines from the sim's data, to a UDP listener.
func TestEFBOutput(t *testing.T) {
	r := newRig(t, 2)
	l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r.ins[1].AddPanel("efb", efbout.New(l.LocalAddr().String(), "fshub"))
	got := map[string]string{}
	buf := make([]byte, 512)
	l.SetReadDeadline(time.Now().Add(6 * time.Second))
	for got["XGPS"] == "" || got["XATT"] == "" || got["DATA"] == "" {
		n, _, err := l.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("got %v: %v", got, err)
		}
		s := string(buf[:n])
		got[s[:4]] = s
	}
	if !strings.HasPrefix(got["XGPS"], "XGPSfshub,151.000,-33.900,1066.8,") {
		t.Fatalf("XGPS = %q", got["XGPS"])
	}
	if !strings.HasPrefix(got["XATT"], "XATTfshub,") {
		t.Fatalf("XATT = %q", got["XATT"])
	}
}

// X-Plane facade: an RREF subscription is answered from the bus, and a
// CMND reaches the sim.
func TestXPlaneFacade(t *testing.T) {
	r := newRig(t, 2)
	xp := xplaneudp.New("127.0.0.1:0")
	r.ins[1].AddPanel("xp", xp)
	waitFor(t, "facade listening", 4*time.Second, func() bool { return xp.Addr() != nil })
	c, err := net.DialUDP("udp4", nil, xp.Addr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	req := make([]byte, 5+4+4+400)
	copy(req, "RREF\x00")
	binary.LittleEndian.PutUint32(req[5:], 10) // 10 Hz
	binary.LittleEndian.PutUint32(req[9:], 7)  // our index
	copy(req[13:], "sim/cockpit2/gauges/indicators/airspeed_kts_pilot")
	c.Write(req)
	buf := make([]byte, 512)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		n, err := c.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		if n >= 13 && string(buf[:5]) == "RREF," {
			idx := binary.LittleEndian.Uint32(buf[5:])
			v := math.Float32frombits(binary.LittleEndian.Uint32(buf[9:]))
			if idx == 7 && v == 100 {
				break
			}
		}
	}
	// the facade is a unit of COM 1: the flip is a change to COM 1's state,
	// which the gateway carries out
	waitFor(t, "the facade has COM 1's frequencies", 5*time.Second, func() bool {
		com, ok := xp.Controls().Com()
		return ok && com.Active == 118100
	})
	c.Write(append([]byte("CMND\x00"), "sim/radios/com1_standy_flip"...))
	waitFor(t, "COM flip in the sim", 6*time.Second, hasSet(r, "set COM_RADIO_STANDBY_SWAP 1 1"))
}

// MobiFlight: the board answers info and config; a button press and a fast
// encoder turn become sim commands through the mapping.
func TestMobiFlightBoard(t *testing.T) { synctest.Test(t, testMobiFlightBoard) }

func testMobiFlightBoard(t *testing.T) {
	if got := string(mobiflight.Encode(19, "my,name;x/y")); got != "19,my/,name/;x//y;" {
		t.Fatalf("encode %q", got)
	}
	devs := mobiflight.ParseConfig("1.5.Btn AP:8.2.3.0.HDG:")
	if len(devs) != 2 || devs[0].Type != mobiflight.DevButton || devs[0].Name != "Btn AP" || devs[1].Type != mobiflight.DevEncoder || devs[1].Name != "HDG" {
		t.Fatalf("config %+v", devs)
	}

	r := newRig(t, 2)
	hostSide, boardSide := net.Pipe()
	m := mobiflight.Mapping{
		Buttons:  map[string]mobiflight.ButtonMap{"Btn AP": {Press: &mobiflight.Action{Set: "AP_MASTER", Value: 1}}},
		Encoders: map[string]mobiflight.EncoderMap{"HDG": {Inc: "HEADING_BUG", Step: 1, Fast: 10}},
	}
	b := mobiflight.NewBoard("COM9", hostSide, m)
	waitFor(t, "gateway up", 4*time.Second, func() bool { return len(r.ins[1].Directory().ByRole("sim")) == 1 })
	r.ins[1].AddPanel("mf:COM9", b)
	// the board's firmware
	rd := mobiflight.NewReader(boardSide)
	go func() {
		for {
			id, _, err := rd.Next()
			if err != nil {
				return
			}
			switch id {
			case mobiflight.CmdGetInfo:
				boardSide.Write(mobiflight.Encode(mobiflight.CmdInfo, "MobiFlight Mega", "Panel1", "SN-1234", "2.5.1", "1.0"))
			case mobiflight.CmdGetConfig:
				boardSide.Write(mobiflight.Encode(mobiflight.CmdInfo, "1.5.Btn AP:8.2.3.0.HDG:"))
				boardSide.Write(mobiflight.Encode(mobiflight.CmdButtonChange, "Btn AP", "0"))
			}
		}
	}()
	// the board is a unit of AP 1's controls: the button asks for the
	// autopilot on, and the gateway presses the aircraft's key
	waitFor(t, "AP master from the button", 6*time.Second, hasSet(r, "set AP_MASTER 0 1"))
	// a fast turn left is 10 steps from the aircraft's heading bug (0):
	// one new bug, set once
	waitFor(t, "the board has the autopilot's references", 5*time.Second, func() bool {
		_, ok := b.Controls().APC()
		return ok
	})
	time.Sleep(time.Second)
	boardSide.Write(mobiflight.Encode(mobiflight.CmdEncoderChange, "HDG", "1"))
	waitFor(t, "heading bug from the encoder", 5*time.Second, hasSet(r, "set HEADING_BUG 0 350"))
	if d := b.Devices(); len(d) != 2 {
		t.Fatalf("devices %+v", d)
	}
	if !strings.Contains(b.Descriptor().Impl, "SN-1234") {
		t.Fatalf("impl %q", b.Descriptor().Impl)
	}
}

// RealSimGear: a GNS530 bezel on one host drives the GNS on another. Knob
// detents are coalesced, a short press is a key press and a long press is
// only a hold.
func TestRealSimGearBezel(t *testing.T) { synctest.Test(t, testRealSimGearBezel) }

func testRealSimGearBezel(t *testing.T) {
	r := newRig(t, 2)
	env := &navbus.Env{DB: navdb.Demo()}
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gns)

	hostSide, unitSide := net.Pipe()
	defer unitSide.Close()
	go unitSide.Write([]byte(`\####RealSimGear#RealSimGear-GNS530#1#4.2.7-g4#0000000000#/` + "\n"))
	b, err := realsimgear.Open("COM4", hostSide, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Descriptor().Impl, "RealSimGear-GNS530") {
		t.Fatalf("impl %q", b.Descriptor().Impl)
	}
	r.ins[0].AddPanel("rsg:0000000000", b)
	waitFor(t, "the GNS and the sim on the bus", 4*time.Second, func() bool {
		n := 0
		for _, p := range r.ins[0].Directory().List() {
			if p.Desc != nil && p.Desc.HasCap("keys.gns530") {
				n++
			}
		}
		return n == 1 && len(r.ins[1].Directory().ByRole("sim")) == 1
	})
	send := func(lines ...string) {
		for _, l := range lines {
			unitSide.Write([]byte(l + "\n"))
		}
	}
	count := func(s string) int {
		n := 0
		for _, x := range r.sim.SetsCopy() {
			if x == s {
				n++
			}
		}
		return n
	}

	waitFor(t, "the GNS has COM 1's frequencies", 5*time.Second, func() bool {
		c, ok := gns.Controls().Com()
		return ok && c.Standby == 121500
	})
	send("ENC_COM_INNER_UP", "ENC_COM_INNER_UP")
	// the GNS is a unit of COM 1: two 25 kHz steps from 121.500 end as one
	// standby frequency, which the gateway sets
	waitFor(t, "the COM standby two channels up", 5*time.Second, func() bool { return count("set COM_RADIO_STANDBY_SET 1 121550") >= 1 })

	// long press: the hold action only (121.500), no COM swap
	send("BTN_COM_FF=1")
	time.Sleep(realsimgear.HoldTime + 300*time.Millisecond)
	send("BTN_COM_FF=0")
	// short press: one swap
	send("BTN_COM_FF=1", "BTN_COM_FF=0")
	waitFor(t, "COM swap from a short press", 3*time.Second, func() bool { return count("set COM_RADIO_STANDBY_SWAP 1 1") >= 1 })
	time.Sleep(300 * time.Millisecond)
	if n := count("set COM_RADIO_STANDBY_SWAP 1 1"); n != 1 {
		t.Fatalf("%d COM swaps, want 1 (the hold must not swap)", n)
	}

	// PUSH C/V moves the tuning cursor to VLOC
	send("BTN_NAV_COM_TOG=1", "BTN_NAV_COM_TOG=0")
	waitFor(t, "tuning cursor on VLOC", 3*time.Second, func() bool { return !gns.U.Radios().ComSel })
}

// FIX Gateway: netfix "KEY;value;flags" lines reach the gateway.
func TestFIXGatewayFeed(t *testing.T) {
	r := newRig(t, 2)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	r.ins[1].AddPanel("fix", fixgw.New(ln.Addr().String()))
	ln.(*net.TCPListener).SetDeadline(time.Now().Add(6 * time.Second))
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(c)
	seen := map[string]string{}
	for len(seen) < 3 || seen["IAS"] == "" || seen["LAT"] == "" {
		line, err := br.ReadString('\n')
		if err == io.EOF || err != nil {
			t.Fatalf("seen %v: %v", seen, err)
		}
		f := strings.Split(strings.TrimSpace(line), ";")
		if len(f) != 3 || len(f[2]) != 5 {
			t.Fatalf("bad line %q", line)
		}
		seen[f[0]] = f[1]
	}
	if seen["IAS"] != "100" || seen["LAT"] != "-33.900001525878906" && !strings.HasPrefix(seen["LAT"], "-33.9") {
		t.Fatalf("values %v", seen)
	}
}
