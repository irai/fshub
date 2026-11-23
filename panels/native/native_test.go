package native

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/firmware/fsbuspico"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// picoPort is the Pico's serial port in the test: bytes from the host
// arrive through a pipe.
type picoPort struct {
	mu  sync.Mutex
	in  []byte
	out io.Writer
}

func (p *picoPort) feed(r io.Reader) {
	b := make([]byte, 256)
	for {
		n, err := r.Read(b)
		if err != nil {
			return
		}
		p.mu.Lock()
		p.in = append(p.in, b[:n]...)
		p.mu.Unlock()
	}
}
func (p *picoPort) Buffered() int { p.mu.Lock(); defer p.mu.Unlock(); return len(p.in) }
func (p *picoPort) ReadByte() (byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.in) == 0 {
		return 0, io.EOF
	}
	c := p.in[0]
	p.in = p.in[1:]
	return c, nil
}
func (p *picoPort) Write(b []byte) (int, error) { return p.out.Write(b) }

type hooks struct{ s *simtest.FakeSim }

func (h hooks) Connect(context.Context) (bus.SimPanel, error) { return sim.New(h.s), nil }

func TestNativePicoOnTheBus(t *testing.T) {
	// bus: instance 1 is the gateway (fake sim), instance 2 hosts the Pico
	net := bus.NewMemNet()
	fake := simtest.New()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = hooks{fake}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}

	// the USB cable
	hostR, picoW := io.Pipe()
	picoR, hostW := io.Pipe()
	pp := &picoPort{out: picoW}
	go pp.feed(picoR)

	// the Pico firmware
	var mu sync.Mutex
	var gotCom string
	var gotKeys []string
	link := fsbuspico.New(pp, fsbuspico.Descriptor{
		Type: "fshub.radio", Name: "RadioPanel", Version: "1.0.0",
		Publishes: []labels.Label{labels.SwitchState}, Subscribes: []labels.Label{labels.ComNav},
		Accepts: []labels.Cmd{labels.CmdKey},
	})
	link.OnSignal = func(l labels.Label, st codec.Status, rec []byte) {
		if l == labels.ComNav {
			mu.Lock()
			gotCom = labels.DecodeComNav(rec).Com1A
			mu.Unlock()
		}
	}
	link.OnCommand = func(c labels.Cmd, rec []byte) uint8 {
		mu.Lock()
		gotKeys = append(gotKeys, labels.DecodeText(rec).Text)
		mu.Unlock()
		return labels.StatusOK
	}
	actions := make(chan func(), 8)
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() { // the Pico's main loop
		for {
			select {
			case <-stop:
				return
			case a := <-actions:
				a()
			default:
			}
			link.Poll()
			time.Sleep(time.Millisecond)
		}
	}()

	// identify, as panel.PanelCtxt does
	br := bufio.NewReader(hostR)
	hostW.Write([]byte("panel\n"))
	line, err := br.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "panel,RadioPanel,fsbus-") {
		t.Fatalf("identify answer %q %v", line, err)
	}
	if !IsNative(strings.Split(line, ",")[2]) {
		t.Fatal("not recognised as native")
	}
	px, err := Open(br, hostW, func() error { hostW.Close(); return nil }, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if d := px.Descriptor(); d.Type != "fshub.radio" || d.Short != "RADIO" || d.Kind != bus.KindHardwareNative {
		t.Fatalf("descriptor %+v", d)
	}
	ins[1].AddPanel("usb:RadioPanel@COM7", px)

	wait := func(what string, cond func() bool) {
		t.Helper()
		for end := time.Now().Add(4 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("timed out: %s", what)
			}
		}
	}
	// the Pico gets COM_NAV from the sim (and only what it subscribed to)
	wait("COM1 on the Pico", func() bool { mu.Lock(); defer mu.Unlock(); return gotCom == "118.100" })
	// the Pico flips a switch: a command to the sim, and its switch state
	wait("gateway up", func() bool { return len(ins[1].Directory().ByRole("sim")) == 1 })
	num, _ := labels.SimVarByName("COM_RADIO_STANDBY_SWAP")
	actions <- func() {
		link.Command(labels.CmdSimSet, "sim", labels.SimSetCmd{Var: num, Index: 1, Value: 1}.Append(nil))
		link.Publish(labels.SwitchState, codec.Normal, labels.BitsRec{Bits: []byte{0x01}}.Append(nil))
	}
	wait("swap in the sim", func() bool {
		for _, s := range fake.SetsCopy() {
			if s == "set COM_RADIO_STANDBY_SWAP 1 1" {
				return true
			}
		}
		return false
	})
	wait("switch state on the FS host", func() bool {
		s, ok := ins[0].Latest(labels.SwitchState, 0)
		return ok && labels.DecodeBits(s.Rec).Bit(0)
	})
	// another panel presses a key on the Pico
	_, port, _ := ins[1].Panel("usb:RadioPanel@COM7")
	addr := port.Addr()
	var res bus.Result
	wait("KEY acknowledged by the Pico", func() bool {
		r, err := px.toPanelForTest(addr, "FLIP")
		res = r
		return err == nil && r.Status == labels.StatusOK
	})
	_ = res
	mu.Lock()
	defer mu.Unlock()
	if len(gotKeys) == 0 || gotKeys[0] != "FLIP" {
		t.Fatalf("keys %v", gotKeys)
	}
}

func (p *Proxy) toPanelForTest(_ bus.Addr, key string) (bus.Result, error) {
	return p.toPanel(labels.CmdKey, labels.TextCmd{Text: key}.Append(nil)), nil
}
