//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package fontfile

import "os"

func openFile(path string) (*os.File, error) { return os.Open(path) }
