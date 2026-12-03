//go:build linux

package wayland

import (
	"syscall"
	"time"
)

// waitReadable blocks for up to timeout or until fd becomes readable.
func waitReadable(fd int, timeout time.Duration) {
	var set syscall.FdSet
	fdSet(&set, fd)
	tv := syscall.NsecToTimeval(timeout.Nanoseconds())
	_, _ = syscall.Select(fd+1, &set, nil, nil, &tv)
}
