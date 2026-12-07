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
