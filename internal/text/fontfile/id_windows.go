//go:build windows

package fontfile

import (
	"os"
	"syscall"
)

// fileID returns the volume serial number and file index of the file at
// path. A file replaced by a rename gets a new index even when its size and
// modification time, which Windows records with coarse precision, are
// unchanged.
func fileID(path string, _ os.FileInfo) (dev, ino uint64) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0
	}
	h, err := syscall.CreateFile(name, 0,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 0, 0
	}
	defer syscall.CloseHandle(h)
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err != nil {
		return 0, 0
	}
	return uint64(info.VolumeSerialNumber), uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
}
