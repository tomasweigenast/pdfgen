//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly || solaris || illumos || aix)

package urls

import (
	"fmt"
	"os"
)

// openFile opens path read-only after checking that it names a regular
// file, as these systems have no non-blocking open. The caller still checks
// the type of the open descriptor.
func openFile(path string) (*os.File, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return os.Open(path)
}
