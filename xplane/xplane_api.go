package xplane

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"net"
	"strconv"
	"time"

	"github.com/irai/fshub/simconnect"
)

const localUDPPort = 49002
const xplaneUDPPort = 49000

var udp49000BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: xplaneUDPPort}

var (
	xplaneCMND = []byte{'C', 'M', 'N', 'D', 0x00}
	xplaneRREF = []byte{'R', 'R', 'E', 'F', 0x00}
	xplaneDREF = []byte{'D', 'R', 'E', 'F', 0x00}
	xplaneDATA = []byte{'D', 'A', 'T', 'A', 0x00}
	xplaneDSEL = []byte{'D', 'S', 'E', 'L', 0x00}
	xplaneISE4 = []byte{'I', 'S', 'E', '4', 0x00}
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

const cmdDataPacketLen = 36

type dataPacket []byte

func (c dataPacket) String() string {
	return fmt.Sprintf("type %d, f1 %f, f2 %f, f3 %f, f4 %f, f5 %f, f6 %f, f7 %f, f8 %f", c.Type(), c.Float32_1(), c.Float32_2(), c.Float32_3(), c.Float32_4(), c.Float32_5(), c.Float32_6(), c.Float32_7(), c.Float32_8())
}

func (c dataPacket) Type() uint32 { return simconnect.ToUint32(c[0 : 0+4]) }
func (c dataPacket) Float32_1() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[4 : 4+4]))
}
func (c dataPacket) Float32_2() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[8 : 8+4]))
}
func (c dataPacket) Float32_3() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[12 : 12+4]))
}
func (c dataPacket) Float32_4() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[16 : 16+4]))
}
func (c dataPacket) Float32_5() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[20 : 20+4]))
}
func (c dataPacket) Float32_6() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[24 : 24+4]))
}
func (c dataPacket) Float32_7() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[28 : 28+4]))
}
func (c dataPacket) Float32_8() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[32 : 32+4]))
}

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

// dataFromXPlane reports whether a DATA packet comes from X-Plane. The
// link asks X-Plane (ISE4) to send DATA to the loopback address, so
// X-Plane's arrives from a loopback address; it may also come from the
// address its RREF answers come from. fshub's EFB output broadcasts DATA
// 17 and 20 to port 49002 too, for EFB apps, with -999 in the fields it
// leaves out, and a broadcast arrives from the host's LAN address. Taken as
// X-Plane's, the gateway read its own attitude back and the magnetic
// heading flipped to -999, even with X-Plane paused (2026-12-05). Taking
// DATA only from X-Plane's RREF address dropped X-Plane's own: it came from
// loopback (same day). The reader goroutine calls it.
func (h *XPlane12) dataFromXPlane(from net.Addr) bool {
	ua, _ := from.(*net.UDPAddr)
	if ua == nil {
		return false
	}
	if ua.IP.IsLoopback() || ua.String() == h.xpSrc {
		return true
	}
	if h.dataIgnored == nil {
		h.dataIgnored = map[string]bool{}
	}
	if k := ua.String(); !h.dataIgnored[k] && len(h.dataIgnored) < 8 {
		h.dataIgnored[k] = true
		slog.Info("xplane: ignoring DATA that is not from X-Plane (fshub's EFB output, or another program sending to this port)", "from", ua, "xplane", h.xpSrc)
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

func (t *XPlane12) sendDATA(index uint32, f1, f2, f3, f4, f5, f6, f7, f8 float32) error {
	p := newXPlaneUDPPacket(xplaneDATA, cmdDataPacketLen)
	binary.LittleEndian.PutUint32(p[5:5+4], index) // packet type - index in xplane
	binary.LittleEndian.PutUint32(p[9:9+4], math.Float32bits(f1))
	binary.LittleEndian.PutUint32(p[13:13+4], math.Float32bits(f2))
	binary.LittleEndian.PutUint32(p[17:17+4], math.Float32bits(f3))
	binary.LittleEndian.PutUint32(p[21:21+4], math.Float32bits(f4))
	binary.LittleEndian.PutUint32(p[25:25+4], math.Float32bits(f5))
	binary.LittleEndian.PutUint32(p[29:29+4], math.Float32bits(f6))
	binary.LittleEndian.PutUint32(p[33:33+4], math.Float32bits(f7))
	binary.LittleEndian.PutUint32(p[37:37+4], math.Float32bits(f8))
	if _, err := t.conn.WriteTo(p, t.dest()); err != nil {
		return err
	}
	return nil
}

func (t *XPlane12) sendISE4(addr net.UDPAddr) error {
	p := newXPlaneUDPPacket(xplaneISE4, 32)
	binary.LittleEndian.PutUint32(p[5:5+4], 64) // udp data
	copy(p[9:9+16], addr.IP.To4().String())
	copy(p[25:25+8], strconv.Itoa(int(addr.Port)))
	binary.LittleEndian.PutUint32(p[33:33+4], 1) // 1 - enable IP, 0 - disable IP
	if _, err := t.conn.WriteTo(p[:], t.dest()); err != nil {
		return err
	}
	return nil
}

func (t *XPlane12) sendDSEL(values []int) error {
	packet := newXPlaneUDPPacket(xplaneDSEL, len(values)*4)
	dst := packet[5:]
	for i := 0; i < len(values); i++ {
		binary.LittleEndian.PutUint32(dst[i*4:i*4+4], uint32(values[i]))
	}
	if _, err := t.conn.WriteTo(packet[:], t.dest()); err != nil {
		return err
	}
	return nil
}
