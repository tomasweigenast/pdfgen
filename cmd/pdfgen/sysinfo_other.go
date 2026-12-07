//go:build !linux && !darwin

package main

import (
	"runtime"
	"strings"
)

func readSystemInfo() systemInfo {
	system := runtime.GOOS
	if system == "windows" {
		system = "Windows"
	} else if system != "" {
		system = strings.ToUpper(system[:1]) + system[1:]
	}
	return systemInfo{System: system, Machine: machineName()}
}
