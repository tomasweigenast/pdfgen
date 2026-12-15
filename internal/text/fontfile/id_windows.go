//go:build windows

package fontfile

import (
	"os"
	"syscall"
)

// fileID returns the volume serial number and file index of the open file
// fd. A file replaced by a rename gets a new index even when its size and
// modification time, which Windows records with coarse precision, are
// unchanged. It reads the descriptor, so it describes the file that was
// opened and not whatever the path names now.
func fileID(fd *os.File, _ os.FileInfo) (dev, ino uint64) {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(fd.Fd()), &info); err != nil {
		return 0, 0
	}
	return uint64(info.VolumeSerialNumber), uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
}
