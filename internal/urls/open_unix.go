//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly || solaris || illumos || aix

package urls

import (
	"os"
	"syscall"
)

// openFile opens path read-only without blocking, so that a FIFO without a
// writer cannot hang the caller. The caller checks the type of the open
// descriptor.
func openFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
