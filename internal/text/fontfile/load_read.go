//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package fontfile

import "os"

// load copies size bytes of fd into the heap; see readCopy.
func load(fd *os.File, size int64) ([]byte, func([]byte) error, error) {
	data, err := readCopy(fd, size)
	return data, nil, err
}
