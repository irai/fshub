//go:build linux || darwin || freebsd

package bus

import (
	"net"
	"syscall"
)

// setMulticastIf makes multicast sent from c leave by the interface with
// address ip.
func setMulticastIf(c *net.UDPConn, ip net.IP) {
	ip4 := ip.To4()
	if ip4 == nil {
		return
	}
	rc, err := c.SyscallConn()
	if err != nil {
		return
	}
	rc.Control(func(fd uintptr) {
		syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, [4]byte{ip4[0], ip4[1], ip4[2], ip4[3]})
	})
}

// setBroadcast lets c send to the broadcast address.
func setBroadcast(c *net.UDPConn) {
	if rc, err := c.SyscallConn(); err == nil {
		rc.Control(func(fd uintptr) {
			syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
		})
	}
}

// reuseControl lets several sockets bind the bus port (the multicast and
// broadcast listeners, and a second instance on the same host).
func reuseControl(network, address string, c syscall.RawConn) error {
	return c.Control(func(fd uintptr) {
		syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	})
}
