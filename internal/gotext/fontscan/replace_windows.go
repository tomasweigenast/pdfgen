package fontscan

import (
	"errors"
	"os"
	"syscall"
)

func indexReplacementBlocked(path string, err error) bool {
	const sharingViolation = syscall.Errno(32)
	if !errors.Is(err, sharingViolation) && !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		return false
	}
	// A reader can prevent replacement on Windows. Keep the previous
	// file and use the refreshed in-memory index for this process.
	info, statErr := os.Stat(path)
	return statErr == nil && info.Mode().IsRegular()
}
