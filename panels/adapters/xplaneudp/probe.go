package xplaneudp

import (
	"bytes"
	"encoding/binary"
	"math"
	"net"
	"time"
)

// The facade's own check for X-Plane on this host. Panels may not import
// the simulator connectors (fs/facility imports_test.go), and the facade
// speaks X-Plane's protocol anyway.

// versionRef is the dataref only X-Plane answers with a value above 0 (the
// facade answers 0 for it, as for every dataref it doesn't serve).
const versionRef = "sim/version/xplane_internal_version"

// probeIndex is the RREF index of the probe, far from the ones clients use.
const probeIndex = int32(0x7e570002)

// recheck is how often a running facade looks for X-Plane on this host,
// which may start after it.
var recheck = 10 * time.Second

// runsHere reports whether X-Plane runs on this host: it answers the
// version request on the loopback address, IPv6 first. X-Plane listens on
// both, and the IPv4 port may already be the facade's, which would answer
// the IPv4 request itself (Windows let it bind beside X-Plane, 2026-12-05).
func runsHere() bool {
	for _, to := range []*net.UDPAddr{
		{IP: net.IPv6loopback, Port: xplanePort},
		{IP: net.IPv4(127, 0, 0, 1), Port: xplanePort},
	} {
		c, err := net.ListenUDP("udp", &net.UDPAddr{IP: to.IP})
		if err != nil {
			continue // no IPv6 on this host
		}
		ok := askVersion(c, to)
		c.Close()
		if ok {
			return true
		}
	}
	return false
}

func rref(freq, idx int32, ref string) []byte {
	b := make([]byte, 13+400)
	copy(b, "RREF\x00")
	binary.LittleEndian.PutUint32(b[5:], uint32(freq))
	binary.LittleEndian.PutUint32(b[9:], uint32(idx))
	copy(b[13:], ref)
	return b
}

// askVersion asks to for X-Plane's version and reports whether a version
// above 0 came back.
func askVersion(c *net.UDPConn, to *net.UDPAddr) bool {
	if _, err := c.WriteTo(rref(5, probeIndex, versionRef), to); err != nil {
		return false
	}
	defer func() {
		// twice: a lost unsubscribe leaves X-Plane streaming the value
		c.WriteTo(rref(0, probeIndex, versionRef), to)
		c.WriteTo(rref(0, probeIndex, versionRef), to)
	}()
	buf := make([]byte, 1024)
	for end := time.Now().Add(500 * time.Millisecond); time.Now().Before(end); {
		c.SetReadDeadline(end)
		n, _, err := c.ReadFrom(buf)
		if err != nil {
			return false
		}
		if n < 5 || !bytes.Equal(buf[:4], []byte("RREF")) {
			continue
		}
		for i := 5; i+8 <= n; i += 8 {
			if int32(binary.LittleEndian.Uint32(buf[i:])) == probeIndex &&
				math.Float32frombits(binary.LittleEndian.Uint32(buf[i+4:])) > 0 {
				return true
			}
		}
	}
	return false
}
