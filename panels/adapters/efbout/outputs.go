package efbout

import (
	"log/slog"
	"net"
	"slices"
)

// beaconAddr is X-Plane's beacon multicast group.
var beaconAddr = &net.UDPAddr{IP: net.IPv4(239, 255, 1, 1), Port: 49707}

// outputs are the sockets the packets leave by. For a single address it is
// one socket. For the broadcast address it is one per network this host is
// on, each sending to that network's own broadcast address: the system
// sends 255.255.255.255, and multicast, out of one interface of its
// choosing, which on Windows is the one with the lowest metric. With WSL,
// Hyper-V or a VPN installed that can be a virtual adapter, and the tablet
// hears nothing.
type outputs struct {
	to   *net.UDPAddr
	nets []network
	outs []output
	fail bool // the last refresh could not open a socket: logged once
}

// network is an IPv4 network this host is on.
type network struct {
	ip    [4]byte // this host's address
	bcast [4]byte
}

type output struct {
	c  *net.UDPConn
	to *net.UDPAddr
}

// broadcasting reports whether the output is for every host. Sent to one
// address, it is for that address alone, with no beacon (and tests stay
// off the LAN).
func (o *outputs) broadcasting() bool { return o.to.IP.Equal(net.IPv4bcast) }

// refresh opens the sockets, again if the host's networks have changed or
// one could not be opened.
func (o *outputs) refresh() {
	nets := []network{{}}
	if o.broadcasting() {
		nets = hostNetworks()
	}
	if slices.Equal(nets, o.nets) && len(o.outs) == len(nets) {
		return
	}
	o.close()
	o.nets = nets
	failed := false
	for _, n := range nets {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: n.ip[:]})
		if err != nil {
			failed = true
			if !o.fail {
				slog.Error("efbout: open socket", "ip", net.IP(n.ip[:]), "error", err)
			}
			continue
		}
		to := o.to
		if o.broadcasting() {
			setSendOptions(c, n.ip)
			to = &net.UDPAddr{IP: n.bcast[:], Port: o.to.Port}
		}
		o.outs = append(o.outs, output{c, to})
	}
	o.fail = failed
}

func (o *outputs) send(b []byte) {
	for _, x := range o.outs {
		x.c.WriteToUDP(b, x.to)
	}
}

// beacon sends b to X-Plane's beacon group on every network.
func (o *outputs) beacon(b []byte) {
	if !o.broadcasting() {
		return
	}
	for _, x := range o.outs {
		x.c.WriteToUDP(b, beaconAddr)
	}
}

func (o *outputs) close() {
	for _, x := range o.outs {
		x.c.Close()
	}
	o.outs = nil
}

// hostNetworks lists the networks a tablet could be on.
func hostNetworks() []network {
	var out []network
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagBroadcast == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := networkOf(a); ok {
				out = append(out, n)
			}
		}
	}
	return out
}

// networkOf returns the network of an interface address, if it is IPv4 and
// has a broadcast address. Self-assigned addresses (169.254) are left out:
// that interface has no network yet.
func networkOf(a net.Addr) (network, bool) {
	ipn, ok := a.(*net.IPNet)
	if !ok {
		return network{}, false
	}
	ip := ipn.IP.To4()
	ones, bits := ipn.Mask.Size()
	if ip == nil || ip.IsLinkLocalUnicast() || ip.IsLoopback() || bits-ones < 2 {
		return network{}, false
	}
	mask := ipn.Mask[len(ipn.Mask)-4:]
	n := network{ip: [4]byte(ip)}
	for i := range n.bcast {
		n.bcast[i] = ip[i] | ^mask[i]
	}
	return n, true
}
