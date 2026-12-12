package fontscan

import (
	"errors"
	"os"
	"syscall"
	"time"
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

// openIndexFile opens the cache for reading. While another process or
// goroutine renames a new index over the file, Windows can briefly refuse the
// open with a sharing violation, so retry for a short time.
func openIndexFile(path string) (*os.File, error) {
	const sharingViolation = syscall.Errno(32)
	var (
		f   *os.File
		err error
	)
	for attempt := range 50 {
		f, err = os.Open(path)
		if err == nil || !errors.Is(err, sharingViolation) {
			return f, err
		}
		time.Sleep(time.Duration(attempt+1) * time.Millisecond)
	}
	return nil, err
}
