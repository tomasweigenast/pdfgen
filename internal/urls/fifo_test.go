//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package urls

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A file URL that names a FIFO without a writer fails at once instead of
// blocking in open.
func TestFetchFileFIFOWithoutWriterDoesNotBlock(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() {
		resp, err := NewDefaultFetcher().Fetch(context.Background(), PathToURL(fifo), nil)
		if err == nil {
			resp.Body.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a FIFO was fetched")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fetching a FIFO blocked")
	}
}
