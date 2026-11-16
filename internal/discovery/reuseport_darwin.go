//go:build !windows

package discovery

import "syscall"

// setReuseAddr bật SO_REUSEADDR + SO_REUSEPORT.
// Cho phép nhiều app trên cùng máy cùng bind được cổng UDP 9999 (khi test nhiều session).
func setReuseAddr(fd uintptr) error {
	if err := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		return err
	}
	return syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEPORT, 1)
}
