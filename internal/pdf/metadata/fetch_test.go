package metadata

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/urls"
)

type xmpFetcher struct{}

func (xmpFetcher) Fetch(_ context.Context, url string, _ http.Header) (*urls.Response, error) {
	switch url {
	case "test:latin":
		// "é" is the byte 0xE9 in ISO-8859-15.
		return &urls.Response{URL: url, Status: 200, Encoding: "iso-8859-15",
			Body: io.NopCloser(strings.NewReader("<x>\xe9</x>"))}, nil
	case "test:plain":
		return &urls.Response{URL: url, Status: 200, Body: io.NopCloser(strings.NewReader("<y/>"))}, nil
	}
	return nil, &urls.FatalError{URL: url, Err: errors.New("Forbidden URL")}
}

func TestFetchXMP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.xmp")
	if err := os.WriteFile(path, []byte("<z/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := FetchXMP(xmpFetcher{}, []string{"test:latin", "test:plain", path})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"<x>é</x>", "<y/>", "<z/>"}
	if len(got) != len(want) {
		t.Fatalf("got %d fragments, want %d", len(got), len(want))
	}
	for i := range want {
		if string(got[i]) != want[i] {
			t.Errorf("fragment %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestFetchXMPErrors(t *testing.T) {
	_, err := FetchXMP(xmpFetcher{}, []string{"test:plain", "test:forbidden"})
	var fatal *urls.FatalError
	if !errors.As(err, &fatal) {
		t.Errorf("error %v is not the fatal error of the fetcher", err)
	}
	_, err = FetchXMP(xmpFetcher{}, []string{filepath.Join(t.TempDir(), "missing.xmp")})
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("error %v is not a missing file", err)
	}
}

// zeros is a reader of n zero bytes that allocates nothing.
type zeros struct{ n int64 }

func (z *zeros) Read(p []byte) (int, error) {
	if z.n <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > z.n {
		n = z.n
	}
	clear(p[:n])
	z.n -= n
	return int(n), nil
}

type sizedFetcher struct{ size int64 }

func (f sizedFetcher) Fetch(_ context.Context, url string, _ http.Header) (*urls.Response, error) {
	return &urls.Response{URL: url, Status: 200, Body: io.NopCloser(&zeros{f.size})}, nil
}

// The XMP file is held in memory, and again in the packet, so a source that
// never ends cannot be allowed to fill it.
func TestFetchXMPOfAnOversizedFileFails(t *testing.T) {
	_, err := FetchXMP(sizedFetcher{200 << 20}, []string{"test:big"})
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("error = %v, want one about the size", err)
	}
	got, err := FetchXMP(sizedFetcher{maxXMPSize}, []string{"test:limit"})
	if err != nil || len(got) != 1 || int64(len(got[0])) != maxXMPSize {
		t.Fatalf("a file of exactly %d bytes: %d fragments, error %v", maxXMPSize, len(got), err)
	}
}
