package main

import (
	"os"
	"os/exec"
	"testing"
)

// The command must build for the 32-bit targets that Go supports: an int
// there cannot hold the constants that fit a 64-bit one.
func TestBuildsFor32BitTargets(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-compiling takes a while")
	}
	for _, goarch := range []string{"386", "arm"} {
		t.Run(goarch, func(t *testing.T) {
			cmd := exec.Command("go", "build", "-o", os.DevNull, ".")
			cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+goarch, "CGO_ENABLED=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("build for linux/%s: %v\n%s", goarch, err, out)
			}
		})
	}
}

func TestHugeTimeoutIsCapped(t *testing.T) {
	cfg, err := parseArgs([]string{"-t", "9223372036854775807", "in", "out"})
	if err != nil {
		t.Fatal(err)
	}
	f, err := newFetcher(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if f.Timeout <= 0 {
		t.Errorf("timeout = %v, want a positive duration", f.Timeout)
	}
}
