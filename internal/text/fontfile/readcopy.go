package fontfile

import (
	"io"
	"os"
)

// readCopy reads exactly size bytes of fd into a private heap copy. The copy
// never aliases the file, so nothing written to it reaches the file, and its
// length is the size that was stated, even if the file grew since.
func readCopy(fd *os.File, size int64) ([]byte, error) {
	if int64(int(size)) != size || size < 0 {
		return nil, os.ErrInvalid
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(io.NewSectionReader(fd, 0, size), data); err != nil {
		return nil, err
	}
	return data, nil
}
