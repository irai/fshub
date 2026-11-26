// Package fixgw feeds MakerPlane's FIX Gateway (the data broker behind
// pyEfis displays) with the simulator's data from the bus, so pyEfis
// screens can join an fshub cockpit. It is a netfix client: it connects to
// the gateway (TCP 3490 by default) and writes "KEY;value;flags" lines.
// It only talks the network protocol, so no GPL code is linked in.
//
// Keys are FIX Gateway database names (LAT, LONG, ALT, IAS, TAS, GS,
// HEAD, TRACK, PITCH, ROLL); a gateway configured without one of them
// answers "!001" for it, which is ignored. Not yet tested against a
// running FIX Gateway.
package fixgw

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"strconv"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "adapter.fixgw"

// DefaultAddr is FIX Gateway's netfix port on this host.
const DefaultAddr = "localhost:3490"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "FIX Gateway feed (pyEfis)", User: true,
		New: func(cfg panels.Config) (bus.Panel, error) { return New(cfg.Options["addr"]), nil }})
}

// Panel is the FIX Gateway adapter.
type Panel struct{ addr string }

// New connects to addr ("" = localhost:3490).
func New(addr string) *Panel {
	if addr == "" {
		addr = DefaultAddr
	}
	return &Panel{addr: addr}
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindAdapter)
	d.Impl = "fshub fix gateway feed to " + p.addr
	d.Roles = []string{"fixgw"}
	d.Subscribes = []labels.Label{labels.GPSPosition, labels.Attitude, labels.AirData}
	return d
}

// Values returns the FIX keys and values for the latest bus data, and
// whether each set is failed (the "fail" flag).
func Values(port bus.Port) []KV {
	var out []KV
	ok := func(s bus.Signal) bool { return s.Status == bus.Normal && time.Since(s.At) < 3*time.Second }
	if s, have := sensor.Latest(port, labels.GPSPosition); have {
		r := labels.DecodeGPSPosition(s.Rec)
		f := !ok(s) || !r.Fix
		out = append(out, KV{"LAT", r.Lat, f}, KV{"LONG", r.Lon, f}, KV{"GS", float64(r.GSKt), f}, KV{"TRACK", float64(r.TrackTrue), f})
	}
	if s, have := sensor.Latest(port, labels.Attitude); have {
		r := labels.DecodeAttitude(s.Rec)
		f := !ok(s)
		out = append(out, KV{"PITCH", float64(r.Pitch), f}, KV{"ROLL", float64(r.Roll), f}, KV{"HEAD", float64(r.HeadingMag), f})
	}
	if s, have := sensor.Latest(port, labels.AirData); have {
		r := labels.DecodeAirData(s.Rec)
		f := !ok(s)
		out = append(out, KV{"IAS", float64(r.IAS), f}, KV{"TAS", float64(r.TAS), f}, KV{"ALT", float64(r.AltIndFt), f})
	}
	return out
}

// KV is one database write.
type KV struct {
	Key  string
	V    float64
	Fail bool
}

// Line is the netfix write: key;value;flags (annunciate, old, bad, fail,
// secondary fail).
func (kv KV) Line() string {
	flags := "00000"
	if kv.Fail {
		flags = "00010"
	}
	return kv.Key + ";" + strconv.FormatFloat(kv.V, 'f', -1, 64) + ";" + flags + "\n"
}

// Run implements bus.Panel: connect (and reconnect) and write at 10 Hz.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	port.Subscribe(labels.GPSPosition, labels.Attitude, labels.AirData)
	for ctx.Err() == nil {
		d := net.Dialer{Timeout: 3 * time.Second}
		c, err := d.DialContext(ctx, "tcp", p.addr)
		if err != nil {
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
			}
			continue
		}
		slog.Info("fixgw: connected to FIX Gateway", "addr", p.addr)
		go func() { // drain replies ("!001" for keys the gateway lacks)
			r := bufio.NewReader(c)
			for {
				if _, err := r.ReadString('\n'); err != nil {
					return
				}
			}
		}()
		p.feed(ctx, c, port)
		c.Close()
	}
	return nil
}

func (p *Panel) feed(ctx context.Context, c net.Conn, port bus.Port) {
	tk := time.NewTicker(100 * time.Millisecond)
	defer tk.Stop()
	last := map[string]string{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
		var out []byte
		for _, kv := range Values(port) {
			l := kv.Line()
			if last[kv.Key] == l {
				continue
			}
			last[kv.Key] = l
			out = append(out, l...)
		}
		if len(out) == 0 {
			continue
		}
		c.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if _, err := c.Write(out); err != nil {
			return
		}
	}
}
