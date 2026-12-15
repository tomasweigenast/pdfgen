//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly || solaris || illumos || aix)

package fontfile

import "os"

// openFile has no non-blocking open here, so it rejects files other than
// regular ones, such as a FIFO, before opening.
func openFile(path string) (*os.File, error) { return openRegular(path) }
