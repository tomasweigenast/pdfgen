//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package fontfile

import (
	"os"
	"syscall"
)

// load maps size bytes of fd read-only.
func load(fd *os.File, size int64) ([]byte, func([]byte) error, error) {
	if size == 0 {
		return []byte{}, nil, nil
	}
	if int64(int(size)) != size {
		return nil, nil, syscall.EFBIG
	}
	data, err := syscall.Mmap(int(fd.Fd()), 0, int(size), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, nil, &os.PathError{Op: "mmap", Path: fd.Name(), Err: err}
	}
	return data, syscall.Munmap, nil
}
