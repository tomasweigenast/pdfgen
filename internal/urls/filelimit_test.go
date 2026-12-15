package urls

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// A regular file is bounded like an HTTP body: one larger than the limit is
// refused before anything is read, and one that grows past the limit while
// it is read is cut there.
func TestFetchFileIsBounded(t *testing.T) {
	defer func(n int64) { maxDecodedBody = n }(maxDecodedBody)
	maxDecodedBody = 1 << 20
	dir := t.TempDir()

	at := filepath.Join(dir, "at.bin")
	if err := os.WriteFile(at, make([]byte, maxDecodedBody), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err := NewDefaultFetcher().Fetch(context.Background(), PathToURL(at), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := io.Copy(io.Discard, resp.Body); err != nil || n != maxDecodedBody {
		t.Errorf("file at the limit: read %d bytes, err = %v; want %d bytes", n, err, maxDecodedBody)
	}
	resp.Body.Close()

	// A sparse file: its size costs no disk space.
	over := filepath.Join(dir, "over.bin")
	f, err := os.Create(over)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxDecodedBody + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if resp, err := NewDefaultFetcher().Fetch(context.Background(), PathToURL(over), nil); err == nil {
		resp.Body.Close()
		t.Error("a file over the limit was opened")
	}

	// A file that grows after it was opened.
	grow := filepath.Join(dir, "grow.bin")
	if err := os.WriteFile(grow, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err = NewDefaultFetcher().Fetch(context.Background(), PathToURL(grow), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := os.Truncate(grow, 4*maxDecodedBody); err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(io.Discard, resp.Body)
	if !errors.Is(err, errBodyTooLarge) || n > maxDecodedBody {
		t.Errorf("growing file: read %d bytes, err = %v; want errBodyTooLarge within the limit", n, err)
	}
}

// The body of a local file tells which file it is and what it was when
// opened, so that consumers can read the file again and check it did not
// change.
func TestFetchFileDescribesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err := NewDefaultFetcher().Fetch(context.Background(), PathToURL(path), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lf, ok := resp.Body.(LocalFile)
	if !ok {
		t.Fatalf("body %T is not a LocalFile", resp.Body)
	}
	name, info := lf.LocalFile()
	if name != path || info.Size() != 3 {
		t.Errorf("LocalFile() = %q, %d bytes; want %q, 3 bytes", name, info.Size(), path)
	}
}
