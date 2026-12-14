//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package fontfile

import "os"

func load(path string) ([]byte, func([]byte) error, error) {
	data, err := os.ReadFile(path)
	if data == nil && err == nil {
		data = []byte{}
	}
	return data, nil, err
}
