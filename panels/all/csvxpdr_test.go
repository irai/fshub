package all

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/csvpanel"
)

// xpdrConn is a CSV hardware panel's cable, driven by a test.
type xpdrConn struct {
	in, out chan []string
	closed  chan struct{}
}

func (c *xpdrConn) ReadMsg() ([]string, error) {
	select {
	case m := <-c.in:
		return m, nil
	case <-c.closed:
		return nil, errors.New("closed")
	}
}

func (c *xpdrConn) WriteMsg(m []string) error {
	select {
	case c.out <- m:
	default:
	}
	return nil
}

func (c *xpdrConn) Close() error {
	select {
	case <-c.closed:
	default:
		close(c.closed)
	}
	return nil
}

// The KT 76C transponder panel (CSV hardware) next to a KX 165 radio panel,
// through the gateway's systems. The firmware subscribes when it is asked to
// identify itself, as cmd/tcppanel does; the port scanner has already used
// up the first request. Each way a CSV panel can work the transponder
// reaches the aircraft, and comes back in the radio notification.
// User report 2026-12-22: the radio panel worked, the transponder did not.
func TestCSVTransponderPanel(t *testing.T) { synctest.Test(t, testCSVTransponderPanel) }

func testCSVTransponderPanel(t *testing.T) {
	ins, _, plane := demoRig(t, 2)
	newConn := func() *xpdrConn {
		return &xpdrConn{in: make(chan []string, 16), out: make(chan []string, 256), closed: make(chan struct{})}
	}
	radio, kt := newConn(), newConn()
	ins[1].AddPanel("csv:kx165", csvpanel.NewConn(radio, "kx165.com.nav", "0.2.0", "1.3.0"))
	ins[1].AddPanel("csv:kt76c", csvpanel.NewConn(kt, "kt76c.transponder", "0.2.0", "0.0.1"))
	waitFor(t, "the demo aircraft", 10*time.Second, func() bool { return plane() != nil })

	select {
	case m := <-kt.out:
		if strings.Join(m, ",") != "panel" {
			t.Fatalf("first line %v, want panel", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the panel is not asked to identify itself, so it never subscribes")
	}
	kt.in <- []string{"panel", "kt76c.transponder", "0.2.0", "0.0.1", "0"}
	kt.in <- []string{"notification", "RADIO"}
	time.Sleep(3 * time.Second)

	shown := func(code, state string) func() bool {
		return func() bool {
			r := plane().GetRadio()
			if r.Transponder != code || r.TransponderState != state {
				return false
			}
			for {
				select {
				case m := <-kt.out:
					// notification,radio, then fs.Radio.ToMsg: the code and state
					if len(m) > 8 && m[1] == fs.NotificationRadio && m[7] == code && m[8] == state {
						return true
					}
				default:
					return false
				}
			}
		}
	}
	for _, step := range []struct{ msg, code, state string }{
		{"set,TRANSPONDER,4521", "4521", fs.TransponderStateStby},
		{"set_n,TRANSPONDER,1,0452", "0452", fs.TransponderStateStby},
		{"inc,TRANSPONDER_DIGIT_1,1", "0453", fs.TransponderStateStby},
		{"inc_n,TRANSPONDER_DIGIT_4,1,1", "1453", fs.TransponderStateStby},
		{"set_s,TRANSPONDER_STATE,1,xpdr_alt", "1453", fs.TransponderStateAlt},
		{"set_s,TRANSPONDER_STATE,0,xpdr_on", "1453", fs.TransponderStateOn},
	} {
		kt.in <- strings.Split(step.msg, ",")
		waitFor(t, step.msg+" reaches the aircraft and the panel", 5*time.Second, shown(step.code, step.state))
		time.Sleep(3 * time.Second)
	}
	ids := plane().Idents()
	kt.in <- strings.Split("set,TRANSPONDER_IDENT,1", ",")
	waitFor(t, "the ident", 5*time.Second, func() bool { return plane().Idents() == ids+1 })
}
