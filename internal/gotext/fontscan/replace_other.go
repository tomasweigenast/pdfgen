//go:build !windows

package fontscan

import "os"

func indexReplacementBlocked(string, error) bool { return false }

func openIndexFile(path string) (*os.File, error) { return os.Open(path) }
