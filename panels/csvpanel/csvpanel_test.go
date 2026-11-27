package csvpanel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// fakeConn is a legacy panel connection driven by the test.
type fakeConn struct {
	in     chan []string
	out    chan []string
	closed chan struct{}
}

func newFakeConn() *fakeConn {
	return &fakeConn{in: make(chan []string, 16), out: make(chan []string, 64), closed: make(chan struct{})}
}

func (c *fakeConn) ReadMsg() ([]string, error) {
	select {
	case m := <-c.in:
		return m, nil
	case <-c.closed:
		return nil, errors.New("closed")
	}
}
func (c *fakeConn) WriteMsg(m []string) error { c.out <- m; return nil }
func (c *fakeConn) Close() error {
	select {
	case <-c.closed:
	default:
		close(c.closed)
	}
	return nil
}

type hooks struct{ s *simtest.FakeSim }

func (h hooks) Connect(context.Context) (bus.SimPanel, error) { return sim.New(h.s), nil }

func TestTranslate(t *testing.T) {
	tests := []struct {
		msg  []string
		id   labels.Cmd
		want string
	}{
		{[]string{"set", "MASTER_BATTERY", "1"}, labels.CmdSimSet, "{6 0 1}"},
		{[]string{"set_n", "THROTTLE", "1", "30"}, labels.CmdSimSet, "{38 1 30}"},
		{[]string{"inc", "heading_bug", "-1"}, labels.CmdSimInc, "{1 0 -1}"},
		{[]string{"inc_n", "COM_RADIO_FREQ_FRACT", "1", "1"}, labels.CmdSimInc, "{49 1 1}"},
	}
	for _, tt := range tests {
		id, rec, err := Translate(tt.msg)
		if err != nil {
			t.Fatalf("%v: %v", tt.msg, err)
		}
		if id != tt.id || fmt.Sprint(labels.DecodeSimSet(rec)) != tt.want {
			t.Errorf("%v: got %v %v", tt.msg, id, labels.DecodeSimSet(rec))
		}
	}
	id, rec, err := Translate([]string{"set_s", "TRANSPONDER_STATE", "1", "xpdr_alt"})
	if err != nil || id != labels.CmdSimSetString || labels.DecodeSimSetString(rec).Value != "xpdr_alt" {
		t.Fatalf("set_s: %v %v", id, err)
	}
	for _, bad := range [][]string{{"set", "NOPE", "1"}, {"set_n", "THROTTLE", "9", "1"}, {"set", "THROTTLE"}, {"inc", "THROTTLE", "x"}} {
		if _, _, err := Translate(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

// A CSV panel plugged into a Pi (instance 2) flips a switch in the sim on
// the FS host (instance 1) and gets radio notifications back, in the same
// CSV it got from the old hub.
func TestCSVPanelOnAnyHost(t *testing.T) {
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
	conn := newFakeConn()
	a := NewConn(conn, "RadioPanel", "serial-1.0.1", "1.0.0")
	a.log = quiet
	ins[1].AddPanel("csv:RadioPanel@COM5", a)

	deadline := time.Now().Add(3 * time.Second)
	for len(ins[1].Directory().ByRole("sim")) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no gateway")
		}
		time.Sleep(10 * time.Millisecond)
	}
	conn.in <- []string{"set", "MASTER_BATTERY", "1"}
	conn.in <- []string{"notification", "RADIO"}
	want := append([]string{"notification", "radio"}, csvRadio(fake.GetRadio()).ToMsg()...)
	gotLine := false
	for !gotLine {
		select {
		case m := <-conn.out:
			if strings.Join(m, ",") == strings.Join(want, ",") {
				gotLine = true
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no radio notification")
		}
	}
	for !contains(fake.SetsCopy(), "set MASTER_BATTERY 0 1") {
		if time.Now().After(deadline) {
			t.Fatalf("sim got %v", fake.SetsCopy())
		}
		time.Sleep(10 * time.Millisecond)
	}
	// the sim changes COM1: a new notification line follows
	fake.Update(func(f *simtest.FakeSim) { f.Rad.Com1ActiveFreq = "124.700" })
	for {
		select {
		case m := <-conn.out:
			if len(m) > 2 && m[2] == "124.70" {
				// unplugging removes the panel from the bus
				conn.Close()
				listed := func() bool {
					for _, p := range ins[0].Directory().List() {
						if p.Short == "CSV" {
							return true
						}
					}
					return false
				}
				for listed() {
					if time.Now().After(deadline.Add(3 * time.Second)) {
						t.Fatal("panel still listed")
					}
					ins[1].RemovePanel("csv:RadioPanel@COM5") // the host does this on Done
					time.Sleep(10 * time.Millisecond)
				}
				return
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no updated notification")
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var _ = fs.NotificationRadio

func TestCSVRadio(t *testing.T) {
	r := csvRadio(fs.Radio{Com1ActiveFreq: "123.60", Com2StandbyFreq: "134.805", Nav1ActiveFreq: "112.85", Com2ActiveFreq: ""})
	if r.Com1ActiveFreq != "123.60" || r.Com2StandbyFreq != "134.80" || r.Nav1ActiveFreq != "112.85" || r.Com2ActiveFreq != "" {
		t.Errorf("%+v", r)
	}
}
