//go:build !windows

package discovery

import "syscall"

// setBroadcast lets the discovery socket send to a subnet broadcast address.
func setBroadcast(fd uintptr) error {
	return syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
}
