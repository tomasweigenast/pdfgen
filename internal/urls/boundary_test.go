package urls

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A body of exactly the size limit is read whole; one byte more fails, also
// when the server announces the length.
func TestFetchHTTPBodyLimitIsExact(t *testing.T) {
	defer func(n int64) { maxDecodedBody = n }(maxDecodedBody)
	maxDecodedBody = 1 << 20
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := maxDecodedBody
		if r.URL.Path == "/over" {
			n++
		}
		w.Header().Set("Content-Length", fmt.Sprint(n))
		w.Write(make([]byte, n))
	}))
	defer srv.Close()
	for path, wantErr := range map[string]bool{"/at": false, "/over": true} {
		resp, err := NewDefaultFetcher().Fetch(context.Background(), srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		switch {
		case wantErr && (!errors.Is(err, errBodyTooLarge) || n > maxDecodedBody):
			t.Errorf("%s: read %d bytes, err = %v; want errBodyTooLarge within the limit", path, n, err)
		case !wantErr && (err != nil || n != maxDecodedBody):
			t.Errorf("%s: read %d bytes, err = %v; want %d bytes and no error", path, n, err, maxDecodedBody)
		}
	}
}

// A redirect chain is bounded, and a chain that comes back to the same URL
// is stopped.
func TestFetchHTTPRedirectChainsAreBounded(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case r.URL.Path == "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			var n int
			fmt.Sscanf(r.URL.Path, "/chain/%d", &n)
			http.Redirect(w, r, fmt.Sprintf("/chain/%d", n+1), http.StatusFound)
		}
	}))
	defer srv.Close()
	for _, path := range []string{"/loop", "/chain/0"} {
		hits.Store(0)
		_, err := NewDefaultFetcher().Fetch(context.Background(), srv.URL+path, nil)
		if err == nil || !strings.Contains(err.Error(), "redirect") {
			t.Errorf("%s: err = %v; want a redirect error", path, err)
		}
		if n := hits.Load(); n > maxRedirects+1 {
			t.Errorf("%s: %d requests, more than the redirect limit", path, n)
		}
	}
}

// Credentials set on the fetcher are not sent to another host that a
// redirect points to.
func TestFetchHTTPRedirectDropsCredentialsForOtherHosts(t *testing.T) {
	got := make(chan http.Header, 1)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Clone()
	}))
	defer other.Close()
	// 127.0.0.1 and localhost are different hosts to the redirect policy.
	target := strings.Replace(other.URL, "127.0.0.1", "localhost", 1) + "/x"
	srv := httptest.NewServer(http.RedirectHandler(target, http.StatusFound))
	defer srv.Close()
	f := NewDefaultFetcher()
	f.Header = http.Header{"Authorization": {"Bearer secret"}, "Cookie": {"session=secret"}}
	resp, err := f.Fetch(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	h := <-got
	for _, name := range []string{"Authorization", "Cookie"} {
		if v := h.Get(name); v != "" {
			t.Errorf("%s sent to the other host: %q", name, v)
		}
	}
}

// An empty AllowedProtocols refuses every scheme, local ones included.
func TestFetchNoAllowedProtocolRefusesEverything(t *testing.T) {
	f := NewDefaultFetcher()
	f.AllowedProtocols = []string{}
	for _, u := range []string{"data:,x", PathToURL(t.TempDir()), "http://127.0.0.1:1/", "https://example.invalid/"} {
		if _, err := f.Fetch(context.Background(), u, nil); err == nil || !strings.Contains(err.Error(), "disallowed protocol") {
			t.Errorf("%s: err = %v; want a disallowed protocol error", u, err)
		}
	}
}

// A callback of the idle timer that runs late, after its read returned and
// the next read started, does not cancel that next read.
func TestIdleBodyLateTimerCallbackIsIgnored(t *testing.T) {
	cancelled := false
	b := newIdleBody(context.Background(), io.NopCloser(strings.NewReader("")), time.Hour, func() { cancelled = true })
	defer b.timer.Stop()
	b.setReading(true)
	b.expire() // the late callback of the timer of an earlier read
	if cancelled || b.expired {
		t.Fatal("a read was cancelled before its deadline")
	}
	b.mu.Lock()
	b.deadline = time.Now().Add(-time.Second)
	b.mu.Unlock()
	b.expire()
	if !cancelled || !b.expired {
		t.Fatal("a read past its deadline was not cancelled")
	}
}
