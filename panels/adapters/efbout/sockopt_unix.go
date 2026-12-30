//go:build linux || darwin || freebsd

package efbout

import "syscall"

func setBroadcast(fd uintptr) {
	syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
}

func setMulticastIf(fd uintptr, ip [4]byte) {
	syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, ip)
}
