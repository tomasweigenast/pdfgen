//go:build unix

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A rendering stopped by a signal must not leave the files of the cache
// behind, and ends with the status of a process killed by that signal.
func TestInterruptRemovesTheCacheFiles(t *testing.T) {
	for _, tt := range []struct {
		sig  syscall.Signal
		exit int
	}{{syscall.SIGINT, 130}, {syscall.SIGTERM, 143}} {
		t.Run(tt.sig.String(), func(t *testing.T) {
			var img bytes.Buffer
			if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
				t.Fatal(err)
			}
			hanging := make(chan struct{}, 1)
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/slow.png" {
					hanging <- struct{}{}
					<-release
					return
				}
				w.Header().Set("Content-Type", "image/png")
				w.Write(img.Bytes())
			}))
			defer srv.Close()
			defer close(release)

			dir := t.TempDir()
			in := writeFile(t, dir, "in.html",
				fmt.Sprintf(`<img src="%[1]s/a.png"><img src="%[1]s/slow.png">`, srv.URL))
			cache := filepath.Join(dir, "cache")
			out := filepath.Join(dir, "out.pdf")

			cmd := exec.Command(binary(t), "--allow-private-networks", "-c", cache, in, out)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()

			select {
			case <-hanging:
			case <-time.After(30 * time.Second):
				cmd.Process.Kill()
				t.Fatal("the command never asked for the slow image")
			}
			// The first image is on disk once the cache folder has a file.
			deadline := time.Now().Add(10 * time.Second)
			for countFiles(cache) == 0 && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if countFiles(cache) == 0 {
				cmd.Process.Kill()
				t.Fatal("the cache folder holds no file while the rendering waits")
			}

			if err := cmd.Process.Signal(tt.sig); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				exitErr, _ := err.(*exec.ExitError)
				if exitErr == nil || exitErr.ExitCode() != tt.exit {
					t.Errorf("wait: %v, want exit status %d", err, tt.exit)
				}
			case <-time.After(10 * time.Second):
				cmd.Process.Kill()
				t.Fatal("the command ignores the signal")
			}
			if n := countFiles(cache); n != 0 {
				t.Errorf("%d files of the cache are left", n)
			}
			if _, err := os.Stat(out); err == nil {
				t.Error("an output file was created")
			}
		})
	}
}

// countFiles counts the files below dir.
func countFiles(dir string) int {
	n := 0
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}
