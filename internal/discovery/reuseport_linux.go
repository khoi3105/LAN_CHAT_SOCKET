//go:build !windows

package discovery

import "syscall"

// soReusePort = 15 (0x0f) trên Linux/Android/Darwin.
// Trong package syscall chuẩn của Go, hằng số này không được export sẵn,
// nên định nghĩa hằng số 15 để bật tính năng chia sẻ cổng UDP trên Unix/Linux.
const soReusePort = 15

// setReuseAddr bật SO_REUSEADDR + SO_REUSEPORT.
// Cho phép nhiều app trên cùng máy cùng bind được cổng UDP 9999 (khi test nhiều session).
func setReuseAddr(fd uintptr) error {
	if err := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		return err
	}
	_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReusePort, 1)
	return nil
}
