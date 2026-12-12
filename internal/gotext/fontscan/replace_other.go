//go:build !windows

package fontscan

func indexReplacementBlocked(string, error) bool { return false }
