//go:build linux

package netx

import (
	"syscall"
	"time"
)

// tcpUserTimeout is TCP_USER_TIMEOUT from linux/tcp.h; the syscall package
// does not name it.
const tcpUserTimeout = 0x12

// setUserTimeout sets TCP_USER_TIMEOUT on a socket.
func setUserTimeout(fd uintptr, timeout time.Duration) error {
	return syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout, int(timeout.Milliseconds()))
}
