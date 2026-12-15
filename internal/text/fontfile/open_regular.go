package fontfile

import (
	"fmt"
	"os"
)

// openRegular opens path read-only after checking that it names a regular
// file, for systems that have no non-blocking open: opening a FIFO without a
// writer would hang there. Open still checks the type of the open
// descriptor, and takes the key and size from it, so a path swapped between
// the two calls cannot make Open describe the wrong file; only the swap to a
// FIFO within that window can block.
func openRegular(path string) (*os.File, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("fontfile: %s is not a regular file", path)
	}
	return os.Open(path)
}
