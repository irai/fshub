// Package efbout sends the aircraft's position and attitude to EFB apps on
// tablets as UDP to port 49002 (broadcast by default), in two formats:
//
//   - the simulator format ForeFlight documents (ForeFlight, Garmin Pilot
//     and others): XGPS once a second and XATT several times a second;
//   - X-Plane's own output (AvPlan and others): DATA packets 20 (position)
//     and 17 (attitude), and while broadcasting, X-Plane's BECN beacon on
//     its multicast group, which AvPlan needs before it takes the DATA
//     packets. The pre-network controller sent these, and AvPlan worked
//     with it.
//
// It runs as an adapter panel (EFB#n) on any instance.
//
// Port 49002, not 4000: EFB apps treat traffic on 4000 as a GDL 90
// hardware receiver. GDL 90 output is not implemented: fshub has no
// traffic source to send.
package efbout

import (
	"context"
	"encoding/binary"
	"math"
	"net"
	"os"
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
	panels.Register(panels.Info{Type: Type, Title: "EFB output (ForeFlight XGPS/XATT, X-Plane DATA for AvPlan)", User: true,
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

// unused marks an X-Plane DATA field with no value, as X-Plane does.
const unused = -999

// DATA builds an X-Plane DATA packet: "DATA\0", then the data set index
// and eight float32 values, little-endian.
func DATA(index uint32, v [8]float32) []byte {
	b := append([]byte("DATA\x00"), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(b[5:], index)
	for _, f := range v {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(f))
	}
	return b
}

// DATA20 is X-Plane's data set 20: latitude, longitude, altitude (ft MSL),
// altitude (ft AGL), on runway, indicated altitude, origin latitude and
// longitude. fshub has no height above ground, so AGL repeats MSL, as
// the pre-network controller sent it.
func DATA20(pos labels.GPSPositionRec) []byte {
	return DATA(20, [8]float32{float32(pos.Lat), float32(pos.Lon), pos.AltFt, pos.AltFt, unused, unused, unused, unused})
}

// DATA17 is X-Plane's data set 17: pitch, roll, true heading, magnetic
// heading.
func DATA17(a labels.AttitudeRec) []byte {
	return DATA(17, [8]float32{a.Pitch, a.Roll, a.HeadingTrue, a.HeadingMag, unused, unused, unused, unused})
}

// BECN builds X-Plane's beacon (X-Plane "Exchanging data with X-Plane",
// BECN): version 1.2, host X-Plane, role master, the UDP port X-Plane
// listens on (49000) and the computer's name.
func BECN(hostname string) []byte {
	b := make([]byte, 21, 21+len(hostname)+3)
	copy(b, "BECN\x00")
	b[5], b[6] = 1, 2                             // beacon version
	binary.LittleEndian.PutUint32(b[7:], 1)       // application: X-Plane
	binary.LittleEndian.PutUint32(b[11:], 114100) // version 11.41
	binary.LittleEndian.PutUint32(b[15:], 1)      // role: master
	binary.LittleEndian.PutUint16(b[19:], 49000)  // X-Plane's UDP port
	b = append(b, hostname...)
	b = append(b, 0)
	return binary.LittleEndian.AppendUint16(b, 49010) // as the controller sent it
}

// beaconAddr is X-Plane's beacon multicast group.
var beaconAddr = &net.UDPAddr{IP: net.IPv4(239, 255, 1, 1), Port: 49707}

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
	// The beacon goes out only when broadcasting: sent to one address, the
	// output is for that address alone (and tests stay off the LAN).
	beacon := ua.IP.Equal(net.IPv4bcast)
	if beacon {
		enableBroadcast(c)
	}
	host, _ := os.Hostname()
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
			a := labels.DecodeAttitude(s.Rec)
			c.WriteToUDP([]byte(XATT(p.name, a)), ua)
			c.WriteToUDP(DATA17(a), ua)
		}
		pos, fresh := labels.GPSPositionRec{}, false
		if s, ok := sensor.Latest(port, labels.GPSPosition); ok && s.Status == bus.Normal && time.Since(s.At) < 3*time.Second {
			pos = labels.DecodeGPSPosition(s.Rec)
			fresh = pos.Fix
		}
		if fresh {
			c.WriteToUDP(DATA20(pos), ua)
		}
		if n%5 != 0 {
			continue
		}
		if fresh {
			c.WriteToUDP([]byte(XGPS(p.name, pos)), ua)
			if beacon {
				c.WriteToUDP(BECN(host), beaconAddr)
			}
		}
	}
}
