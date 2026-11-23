package efbout

import "net"

// enableBroadcast sets SO_BROADCAST (needed on Linux; harmless on Windows).
func enableBroadcast(c *net.UDPConn) {
	rc, err := c.SyscallConn()
	if err != nil {
		return
	}
	rc.Control(func(fd uintptr) { setBroadcast(fd) })
}
