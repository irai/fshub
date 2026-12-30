package efbout

import (
	"net"
	"testing"
)

// Broadcasts go to each network's own broadcast address, and not to
// interfaces with no network.
func TestNetworkOf(t *testing.T) {
	for _, tt := range []struct{ cidr, bcast string }{
		{"192.168.1.100/24", "192.168.1.255"},
		{"172.18.16.1/20", "172.18.31.255"},
		{"169.254.60.48/16", ""}, // self-assigned
		{"100.64.0.1/32", ""},    // VPN, one address
		{"10.0.0.0/31", ""},
		{"127.0.0.1/8", ""},
		{"fe80::1/64", ""},
	} {
		ip, n, err := net.ParseCIDR(tt.cidr)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		got, ok := networkOf(n)
		if ok != (tt.bcast != "") || ok && (net.IP(got.bcast[:]).String() != tt.bcast || !net.IP(got.ip[:]).Equal(ip)) {
			t.Errorf("%s: %v %v, want %q", tt.cidr, got, ok, tt.bcast)
		}
	}
}

// Sent to one address, there is one socket and no beacon.
func TestOneAddress(t *testing.T) {
	o := &outputs{to: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9}}
	o.refresh()
	defer o.close()
	if len(o.outs) != 1 || o.outs[0].to != o.to || o.broadcasting() {
		t.Fatalf("outputs %+v", o.outs)
	}
	c := o.outs[0].c
	if o.refresh(); o.outs[0].c != c {
		t.Fatal("refresh reopened the socket with no change")
	}
}
