//go:build !windows

package discovery

import "syscall"

// setReuseAddr bật SO_REUSEADDR + SO_REUSEPORT.
// Trên macOS/BSD cần SO_REUSEPORT thì nhiều app trên cùng máy
// mới cùng bind được cổng UDP 9999 (chạy thử Alice + Bob trên 1 máy).
func setReuseAddr(fd uintptr) error {
	if err := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		return err
	}
	return syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEPORT, 1)
}
