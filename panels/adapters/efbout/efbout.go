// Package efbout sends the aircraft's position and attitude to EFB apps on
// tablets (ForeFlight, Garmin Pilot and others) in the simulator format
// ForeFlight documents: XGPS once a second and XATT several times a
// second, as UDP to port 49002 (broadcast by default). It runs as an
// adapter panel (EFB#n) on any instance.
//
// Port 49002, not 4000: EFB apps treat traffic on 4000 as a GDL 90
// hardware receiver. GDL 90 output is not implemented: fshub has no
// traffic source to send.
package efbout

import (
	"context"
	"math"
	"net"
	"strconv"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "adapter.efbout"

// DefaultAddr is where EFB apps listen.
const DefaultAddr = "255.255.255.255:49002"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "EFB output (ForeFlight XGPS/XATT)", User: true,
		New: func(cfg panels.Config) (bus.Panel, error) {
			return New(cfg.Options["addr"], cfg.Options["name"]), nil
		}})
}

// Panel is the EFB output adapter.
type Panel struct {
	addr string
	name string
}

// New sends to addr ("" = broadcast on 49002) as simulator name.
func New(addr, name string) *Panel {
	if addr == "" {
		addr = DefaultAddr
	}
	if name == "" {
		name = "fshub"
	}
	return &Panel{addr: addr, name: name}
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindAdapter)
	d.Impl = "fshub efb output"
	d.Roles = []string{"efb-output"}
	d.Subscribes = []labels.Label{labels.GPSPosition, labels.Attitude}
	return d
}

func f(v float64, prec int) string { return strconv.FormatFloat(v, 'f', prec, 64) }

// XGPS formats the position message: longitude, latitude, altitude (m
// MSL), track (true), ground speed (m/s).
func XGPS(name string, pos labels.GPSPositionRec) string {
	return "XGPS" + name + "," + f(pos.Lon, 3) + "," + f(pos.Lat, 3) + "," + f(float64(pos.AltFt)*0.3048, 1) + "," +
		f(float64(pos.TrackTrue), 2) + "," + f(float64(pos.GSKt)*0.514444, 1)
}

// XATT formats the attitude message: true heading, pitch, roll.
func XATT(name string, a labels.AttitudeRec) string {
	hdg := float64(a.HeadingTrue)
	if hdg == 0 && a.HeadingMag != 0 {
		hdg = float64(a.HeadingMag)
	}
	return "XATT" + name + "," + f(math.Mod(hdg+360, 360), 1) + "," + f(float64(a.Pitch), 1) + "," + f(float64(a.Roll), 1)
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	ua, err := net.ResolveUDPAddr("udp4", p.addr)
	if err != nil {
		return err
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return err
	}
	defer c.Close()
	if ua.IP.Equal(net.IPv4bcast) {
		enableBroadcast(c)
	}
	port.Subscribe(labels.GPSPosition, labels.Attitude)
	tk := time.NewTicker(200 * time.Millisecond)
	defer tk.Stop()
	n := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
		}
		n++
		if s, ok := sensor.Latest(port, labels.Attitude); ok && s.Status == bus.Normal && time.Since(s.At) < 3*time.Second {
			c.WriteToUDP([]byte(XATT(p.name, labels.DecodeAttitude(s.Rec))), ua)
		}
		if n%5 != 0 {
			continue
		}
		if s, ok := sensor.Latest(port, labels.GPSPosition); ok && s.Status == bus.Normal && time.Since(s.At) < 3*time.Second {
			pos := labels.DecodeGPSPosition(s.Rec)
			if pos.Fix {
				c.WriteToUDP([]byte(XGPS(p.name, pos)), ua)
			}
		}
	}
}
