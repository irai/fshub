package xplane

import (
	"encoding/binary"
	"math"
	"net"
	"testing"
)

// rrefReply is an RREF reply with one (id, value) pair.
func rrefReply(id int32, v float32) []byte {
	b := []byte("RREF,")
	b = binary.LittleEndian.AppendUint32(b, uint32(id))
	return binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
}

// The link sends by broadcast until X-Plane answers the version probe,
// then to X-Plane alone, and takes RREF data only from X-Plane. Live
// (2026-12-05): fshub's X-Plane UDP facade on the same host answered the
// same subscriptions from port 49000 with its own values, and X-Plane from
// 49001.
func TestOnlyXPlaneData(t *testing.T) {
	h := newTestHandler()
	facade := &net.UDPAddr{IP: net.IPv4(192, 168, 1, 100), Port: 49000}
	xp := &net.UDPAddr{IP: net.IPv4(192, 168, 1, 100), Port: 49001}

	if d := h.dest(); !d.IP.Equal(net.IPv4bcast) || d.Port != xplaneUDPPort {
		t.Fatalf("before the probe the link sends to %v", d)
	}
	if h.fromXPlane(facade, rrefReply(probeID, 0)) {
		t.Fatal("data taken before X-Plane answered")
	}
	if h.xp.Load() != nil {
		t.Fatal("the facade's version 0 passed for X-Plane")
	}
	if h.fromXPlane(xp, rrefReply(probeID, 124419)) {
		t.Fatal("the probe answer itself was taken as data")
	}
	if d := h.dest(); !d.IP.Equal(xp.IP) || d.Port != xplaneUDPPort {
		t.Fatalf("after the probe the link sends to %v, want X-Plane's port 49000", d)
	}
	if !h.fromXPlane(xp, rrefReply(1, 5)) {
		t.Fatal("X-Plane's data dropped")
	}
	if h.fromXPlane(facade, rrefReply(1, 0)) {
		t.Fatal("the facade's data taken")
	}
	if h.fromXPlane(nil, rrefReply(1, 0)) {
		t.Fatal("data with no sender taken")
	}
}

// DATA packets count only from X-Plane's address. Live (2026-12-05):
// fshub's EFB output, on the same host, broadcast DATA 17 to port 49002
// with -999 where X-Plane has the magnetic heading, and the heading
// flipped between the two even with X-Plane paused.
//
// X-Plane sends DATA where the link's ISE4 asks, the loopback address, so
// it arrives from loopback; the EFB output's broadcast arrives from the
// LAN address. Requiring X-Plane's RREF address for DATA too dropped all
// of X-Plane's DATA (live, same day).
func TestOnlyXPlaneDATA(t *testing.T) {
	h := newTestHandler()
	rref := &net.UDPAddr{IP: net.IPv4(192, 168, 1, 100), Port: 49001}
	efb := &net.UDPAddr{IP: net.IPv4(192, 168, 1, 100), Port: 55206}
	for _, xp := range []*net.UDPAddr{
		{IP: net.IPv4(127, 0, 0, 1), Port: 49001},
		{IP: net.IPv6loopback, Port: 49001},
	} {
		if !h.dataFromXPlane(xp) {
			t.Fatalf("X-Plane's DATA from %v dropped", xp)
		}
	}
	if h.dataFromXPlane(efb) || h.dataFromXPlane(nil) {
		t.Fatal("DATA from the EFB output taken")
	}
	h.fromXPlane(rref, rrefReply(probeID, 124419))
	if !h.dataFromXPlane(rref) {
		t.Fatal("DATA from X-Plane's RREF address dropped")
	}
	if h.dataFromXPlane(efb) {
		t.Fatal("DATA from the EFB output taken after the probe")
	}
}
