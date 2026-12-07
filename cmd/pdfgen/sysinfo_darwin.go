package main

import "syscall"

func readSystemInfo() systemInfo {
	info := systemInfo{System: "Darwin", Machine: machineName()}
	if m, err := syscall.Sysctl("hw.machine"); err == nil && m != "" {
		info.Machine = m
	}
	info.Version, _ = syscall.Sysctl("kern.version")
	info.Release, _ = syscall.Sysctl("kern.osrelease")
	return info
}
