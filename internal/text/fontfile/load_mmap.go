//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package fontfile

import (
	"os"
	"syscall"
)

// load maps the bytes of fd read-only, or copies them into the heap when
// the file may be written by the process or by others than its owner (see
// safeToMap).
func load(fd *os.File, st os.FileInfo) ([]byte, func([]byte) error, error) {
	size := st.Size()
	if size == 0 {
		return []byte{}, nil, nil
	}
	if int64(int(size)) != size {
		return nil, nil, syscall.EFBIG
	}
	uid := -1
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		uid = int(sys.Uid)
	}
	if !mapWritable.Load() && !safeToMap(st.Mode(), uid, os.Geteuid()) {
		data, err := readCopy(fd, size)
		return data, nil, err
	}
	data, err := syscall.Mmap(int(fd.Fd()), 0, int(size), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, nil, &os.PathError{Op: "mmap", Path: fd.Name(), Err: err}
	}
	return data, syscall.Munmap, nil
}

// safeToMap reports whether a file of the given mode and owner can be
// mapped by a process running as euid. A mapped file that is truncated
// crashes the process with SIGBUS on the next read of a lost page, and one
// rewritten in place changes under the shaper, which checked its tables
// once. So only files that neither the group nor others may write, and
// that the process may not write either, are mapped: system fonts, owned by
// root. A process running as root may write anything; it maps the files
// that root owns, which nobody else may write.
func safeToMap(mode os.FileMode, uid, euid int) bool {
	if mode.Perm()&0o022 != 0 || uid < 0 {
		return false
	}
	return uid != euid || euid == 0
}
