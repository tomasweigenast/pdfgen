//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package fontfile

import (
	"os"
	"syscall"
)

// fileID returns the device and inode of st. A file replaced by a rename
// gets a new inode even when its size and modification time, which some
// file systems record with coarse precision, are unchanged.
func fileID(_ *os.File, st os.FileInfo) (dev, ino uint64) {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return uint64(sys.Dev), uint64(sys.Ino)
	}
	return 0, 0
}
