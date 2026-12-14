//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package fontfile

import "os"

// fileID reports no identity: files are identified by path, size and
// modification time.
func fileID(os.FileInfo) (dev, ino uint64) { return 0, 0 }
