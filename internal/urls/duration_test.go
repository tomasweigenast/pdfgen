package urls

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A server that keeps a body trickling in, each byte within the idle
// timeout, cannot hold a fetch past its total duration.
func TestFetchHTTPTotalDurationIsBounded(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for {
			w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			select {
			case <-stop:
				return
			case <-r.Context().Done():
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}))
	defer srv.Close()
	defer close(stop)

	f := NewDefaultFetcher()
	f.Timeout = time.Second
	f.maxDuration = 300 * time.Millisecond
	start := time.Now()
	resp, err := f.Fetch(context.Background(), srv.URL, nil)
	if err == nil {
		_, err = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	if elapsed := time.Since(start); err == nil || elapsed > 5*time.Second {
		t.Fatalf("fetch ended after %s with err = %v; want an error after about 300ms", elapsed, err)
	}
	if !errors.Is(err, errFetchTooLong) {
		t.Errorf("err = %v, want errFetchTooLong", err)
	}
}

// NewDefaultFetcher bounds the total time of a fetch; the zero value does
// not.
func TestDefaultFetcherMaxDuration(t *testing.T) {
	if got := NewDefaultFetcher().maxDuration; got != DefaultMaxDuration {
		t.Errorf("NewDefaultFetcher().maxDuration = %s, want %s", got, DefaultMaxDuration)
	}
	if got := new(DefaultFetcher).maxDuration; got != 0 {
		t.Errorf("zero value maxDuration = %s, want 0", got)
	}
}
