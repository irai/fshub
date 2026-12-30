package efbout

import "net"

// setSendOptions lets c send to broadcast addresses (needed on Linux), and
// makes multicast sent from it leave by the interface with address ip.
func setSendOptions(c *net.UDPConn, ip [4]byte) {
	rc, err := c.SyscallConn()
	if err != nil {
		return
	}
	rc.Control(func(fd uintptr) {
		setBroadcast(fd)
		setMulticastIf(fd, ip)
	})
}
