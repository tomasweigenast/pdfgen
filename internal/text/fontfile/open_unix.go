//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly || solaris || illumos || aix

package fontfile

import (
	"os"
	"syscall"
)

// openFile opens path read-only without blocking, so a path swapped for a
// FIFO after the caller looked at it cannot hang Open. The caller checks the
// type of the open descriptor.
func openFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
