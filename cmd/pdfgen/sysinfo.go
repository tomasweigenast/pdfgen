package main

import (
	"fmt"
	"io"
	"runtime"

	"github.com/tomasweigenast/pdfgen"
)

// systemInfo describes the machine the command runs on. Version and Release
// stay empty where the system gives them only through other programs.
type systemInfo struct {
	System, Machine, Version, Release string
}

// printInfo writes what --info shows.
func printInfo(w io.Writer) {
	info := readSystemInfo()
	fmt.Fprintf(w, "System: %s\n", info.System)
	fmt.Fprintf(w, "Machine: %s\n", info.Machine)
	if info.Version != "" {
		fmt.Fprintf(w, "Version: %s\n", info.Version)
	}
	if info.Release != "" {
		fmt.Fprintf(w, "Release: %s\n", info.Release)
	}
	fmt.Fprintf(w, "\npdfgen version: %s\n", pdfgen.Version())
	fmt.Fprintf(w, "Go version: %s\n", runtime.Version())
	fmt.Fprintf(w, "Commit: %s\n", commit)
}

// machineName names the architecture of the build the way the system does,
// for the systems that cannot be asked.
func machineName() string {
	switch runtime.GOARCH {
	case "amd64":
		if runtime.GOOS == "windows" {
			return "AMD64"
		}
		return "x86_64"
	case "386":
		if runtime.GOOS == "windows" {
			return "x86"
		}
		return "i686"
	case "arm64":
		switch runtime.GOOS {
		case "windows":
			return "ARM64"
		case "linux":
			return "aarch64"
		}
		return "arm64"
	}
	return runtime.GOARCH
}
