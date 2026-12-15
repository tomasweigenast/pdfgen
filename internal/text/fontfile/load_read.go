//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package fontfile

import "os"

// load copies size bytes of fd into the heap; see readCopy.
func load(fd *os.File, st os.FileInfo) ([]byte, func([]byte) error, error) {
	data, err := readCopy(fd, st.Size())
	return data, nil, err
}
