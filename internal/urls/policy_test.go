package urls

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A server that sends the headers and then stalls in the body must not hang
// the reader: the timeout also bounds each wait for body bytes.
func TestFetchHTTPSlowBodyTimesOut(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("start"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	f := &DefaultFetcher{Timeout: 200 * time.Millisecond}
	resp, err := f.Fetch(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	done := make(chan error, 1)
	go func() { _, err := io.ReadAll(resp.Body); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("stalled body read without error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stalled body read never returned")
	}
}

// A body that keeps arriving within the timeout is read in full even when
// the whole transfer takes longer than the timeout.
func TestFetchHTTPSteadyBodyIsNotCut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for range 6 {
			w.Write([]byte("chunk"))
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
	}))
	defer srv.Close()
	f := &DefaultFetcher{Timeout: 150 * time.Millisecond}
	_, body := fetchBody(t, f, srv.URL, nil)
	if body != strings.Repeat("chunk", 6) {
		t.Fatalf("body = %q", body)
	}
}

// A gzip bomb: a small compressed body that inflates past the decoded size
// limit must fail instead of filling memory.
func TestFetchHTTPGzipBombIsBounded(t *testing.T) {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zero := make([]byte, 1<<20)
	for range maxDecodedBody>>20 + 1 {
		zw.Write(zero)
	}
	zw.Close()
	bomb := buf.Bytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(bomb)
	}))
	defer srv.Close()
	resp, err := NewDefaultFetcher().Fetch(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	n, err := io.Copy(io.Discard, resp.Body)
	if !errors.Is(err, errBodyTooLarge) {
		t.Fatalf("read %d bytes, err = %v; want errBodyTooLarge", n, err)
	}
	if n > maxDecodedBody {
		t.Fatalf("read %d bytes, more than the limit", n)
	}
}

// Redirects never leave HTTP: a server cannot point the fetcher at a local
// file or a data: URL.
func TestFetchHTTPRedirectToOtherSchemeFails(t *testing.T) {
	for _, target := range []string{"file:///etc/passwd", "data:,x", "ftp://example.com/"} {
		srv := httptest.NewServer(http.RedirectHandler(target, http.StatusFound))
		_, err := NewDefaultFetcher().Fetch(context.Background(), srv.URL, nil)
		srv.Close()
		if err == nil {
			t.Errorf("redirect to %s was followed", target)
		}
	}
}

// An endless body is streamed, never read whole by the fetcher itself.
func TestFetchHTTPEndlessBodyStreams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, 64<<10)
		for r.Context().Err() == nil {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	resp, err := NewDefaultFetcher().Fetch(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if err != nil || n != 8<<20 {
		t.Fatalf("n = %d, err = %v", n, err)
	}
}

func TestFetchBlockPrivateNetworks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	if _, body := fetchBody(t, NewDefaultFetcher(), srv.URL, nil); body != "ok" {
		t.Fatalf("default fetcher: body = %q", body)
	}
	f := NewDefaultFetcher()
	f.BlockPrivateNetworks = true
	// The name resolves to loopback: the check runs on the dialled address,
	// so names and redirects are covered as well as IP literals.
	for _, u := range []string{srv.URL, strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)} {
		_, err := f.Fetch(context.Background(), u, nil)
		if err == nil || !strings.Contains(err.Error(), "private network") {
			t.Errorf("%s: err = %v; want a private network error", u, err)
		}
	}
}

func TestBlockedAddress(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:80": true, "[::1]:80": true, "10.1.2.3:80": true, "172.16.0.1:80": true,
		"192.168.1.1:443": true, "169.254.169.254:80": true, "[fe80::1]:80": true,
		"[fd00::1]:80": true, "0.0.0.0:80": true, "[::]:80": true, "100.64.0.1:80": true,
		"[::ffff:127.0.0.1]:80": true, "[::ffff:10.0.0.1]:80": true, "224.0.0.1:80": true,
		"8.8.8.8:53": false, "93.184.216.34:443": false, "[2606:4700::1111]:443": false,
		"100.128.0.1:80": false, "garbage": true,
	} {
		if got := blockedAddress(addr) != nil; got != want {
			t.Errorf("blockedAddress(%q) blocked = %v, want %v", addr, got, want)
		}
	}
}

// AllowedProtocols applies to every hop of a redirect chain, not only to the
// first URL.
func TestFetchRedirectToDisallowedProtocol(t *testing.T) {
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer tls.Close()
	srv := httptest.NewServer(http.RedirectHandler(tls.URL, http.StatusFound))
	defer srv.Close()
	f := NewDefaultFetcher()
	f.AllowedProtocols = []string{"http"}
	_, err := f.Fetch(context.Background(), srv.URL, nil)
	if err == nil || !strings.Contains(err.Error(), "disallowed protocol") {
		t.Fatalf("err = %v; want a disallowed protocol error", err)
	}
}

func TestIsUNCPath(t *testing.T) {
	for p, want := range map[string]bool{
		`\\server\share\a.css`: true, `//server/share`: true, `/\server\share`: true,
		`\\?\C:\a.css`: true, `C:\a.css`: false, `\a.css`: false, `/a.css`: false,
	} {
		if got := isUNCPath(p); got != want {
			t.Errorf("isUNCPath(%q) = %v, want %v", p, got, want)
		}
	}
}
