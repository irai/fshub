package xplane

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"net"
	"time"
)

const localUDPPort = 49002
const xplaneUDPPort = 49000

var udp49000BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: xplaneUDPPort}

var (
	xplaneCMND = []byte{'C', 'M', 'N', 'D', 0x00}
	xplaneRREF = []byte{'R', 'R', 'E', 'F', 0x00}
	xplaneDREF = []byte{'D', 'R', 'E', 'F', 0x00}
	xplaneDATA = []byte{'D', 'A', 'T', 'A', 0x00}
)

type xplaneUDPPacket []byte

func newXPlaneUDPPacket(p []byte, n int) xplaneUDPPacket {
	packet := make([]byte, 5+n)
	copy(packet[:5], p[:5])
	return xplaneUDPPacket(packet)
}

func (p xplaneUDPPacket) String() string {
	return fmt.Sprintf("header %s, data %x", p[:5], p[5:])
}
func (p xplaneUDPPacket) Data() []byte { return p[5:] }

// probeDataref is the dataref XplaneIsRunning asks for. Only X-Plane
// itself reports a version above zero: fshub's X-Plane UDP facade
// (panels/adapters/xplaneudp) answers RREF too, with 0 for datarefs it
// doesn't serve. Taking any RREF reply as X-Plane made the gateway find its
// own facade every few seconds and restart the demo aircraft (2026-11-28).
const probeDataref = "sim/version/xplane_internal_version"

// probeID is the RREF index of the probe. It is far from the ids a
// connection uses, so a stale stream from an earlier run can't pass for it.
const probeID = int32(0x7e570001)

// XplaneIsRunning reports whether X-Plane answers on UDP 49000 with its
// version.
func XplaneIsRunning() bool {
	c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(0, 0, 0, 0), Port: localUDPPort})
	if err != nil {
		return false
	}
	defer c.Close()
	return probe(c, &udp49000BroadcastAddr)
}

// probe asks to for X-Plane's version on c and reports whether X-Plane
// answered with one.
func probe(c *net.UDPConn, to *net.UDPAddr) bool {
	id := probeID
	if _, err := c.WriteTo(rrefRequest(20, id, probeDataref), to); err != nil {
		return false
	}
	defer func() {
		// Ask twice: a lost unsubscribe leaves X-Plane streaming the probe.
		c.WriteTo(rrefRequest(0, id, probeDataref), to)
		c.WriteTo(rrefRequest(0, id, probeDataref), to)
	}()
	buffer := make([]byte, 1024)
	for i := 0; i < 5; i++ {
		c.SetReadDeadline(time.Now().Add(time.Millisecond * 100))
		n, _, err := c.ReadFrom(buffer)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			slog.Debug("xplane: probe", "to", to, "error", err)
			return false
		}
		if n > 0 && bytes.Equal(buffer[:4], xplaneRREF[:4]) && probeVersion(buffer[:n], id) > 0 {
			return true
		}
	}
	return false
}

// dest is where the link sends: broadcast until X-Plane has answered the
// version probe, then X-Plane's own port 49000. Broadcast also reaches
// fshub's X-Plane UDP facade on any host of the LAN, which takes the
// link's DREF and CMND writes for its own input and answers its RREF
// subscriptions with its own values (2026-12-05: the AP didn't work).
func (h *XPlane12) dest() *net.UDPAddr {
	if a := h.xp.Load(); a != nil {
		return a
	}
	return &udp49000BroadcastAddr
}

// fromXPlane reports whether an RREF packet comes from X-Plane. Until
// X-Plane has answered the version probe, nothing is taken; the answer
// sets its address, and packets from any other address (a facade, a
// stale stream) are dropped after that. The reader goroutine calls it.
func (h *XPlane12) fromXPlane(from net.Addr, b []byte) bool {
	ua, _ := from.(*net.UDPAddr)
	if ua == nil {
		return false
	}
	if h.xpSrc == "" {
		if probeVersion(b, probeID) > 0 {
			h.xpSrc = ua.String()
			h.xp.Store(&net.UDPAddr{IP: ua.IP, Port: xplaneUDPPort, Zone: ua.Zone})
			slog.Info("xplane: X-Plane found", "addr", ua)
			if h.conn != nil {
				h.sendRREF(0, probeID, probeDataref)
			}
		}
		return false
	}
	if ua.String() == h.xpSrc {
		return true
	}
	if !h.otherWarned {
		h.otherWarned = true
		slog.Warn("xplane: ignoring RREF data that is not from X-Plane (is fshub's X-Plane UDP facade running on this network?)", "from", ua, "xplane", h.xpSrc)
	}
	return false
}

// rrefRequest is an RREF subscription (freq 0 ends it).
func rrefRequest(freq int32, id int32, dataref string) []byte {
	b := newXPlaneUDPPacket(xplaneRREF, 4+4+400)
	binary.LittleEndian.PutUint32(b[5:9], uint32(freq))
	binary.LittleEndian.PutUint32(b[9:13], uint32(id))
	copy(b[13:], dataref)
	return b
}

// probeVersion returns the value for index id in an RREF reply ("RREF,"
// then index and float32 pairs), or 0 if the reply doesn't carry it.
func probeVersion(b []byte, id int32) float32 {
	for i := 5; i+8 <= len(b); i += 8 {
		if int32(binary.LittleEndian.Uint32(b[i:])) == id {
			return math.Float32frombits(binary.LittleEndian.Uint32(b[i+4:]))
		}
	}
	return 0
}

func (h *XPlane12) sendCMND(command string) error {
	b := append(xplaneCMND, command...)
	b = append(b, 0x00)
	if _, err := h.conn.WriteTo(b, h.dest()); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) sendRREF(freq int32, id int32, dataref string) error {
	if _, err := h.conn.WriteTo(rrefRequest(freq, id, dataref), h.dest()); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) sendDREF(dataref string, value float32) error {
	b := newXPlaneUDPPacket(xplaneDREF, 4+500)
	binary.LittleEndian.PutUint32(b[5:9], math.Float32bits(value))
	copy(b[9:], dataref)
	if _, err := h.conn.WriteTo(b, h.dest()); err != nil {
		return err
	}
	return nil
}
