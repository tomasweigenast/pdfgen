package testutil

import (
	"compress/gzip"
	"io"
	"net/http"
	"testing"
)

func TestHTTPServer(t *testing.T) {
	root := HTTPServer(t)
	transport := &http.Transport{DisableCompression: true}
	defer transport.CloseIdleConnections()
	get := func(path string, header http.Header) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, root+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header = header
		// A bare transport does not follow redirects, and without
		// compression it sends Accept-Encoding only when asked to.
		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body := io.Reader(resp.Body)
		if resp.Header.Get("Content-Encoding") == "gzip" {
			zr, err := gzip.NewReader(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			body = zr
		}
		data, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(data)
	}

	tests := []struct {
		path     string
		header   http.Header
		status   int
		body     string
		location string
	}{
		{"/gzip", http.Header{"Accept-Encoding": {"gzip"}}, 200, "<html test=ok>", ""},
		{"/gzip", http.Header{}, 200, "<html test=accept-encoding-header-fail", ""},
		{"/auth", http.Header{"Authorization": {"auth"}}, 200, "secret", ""},
		{"/auth", http.Header{}, 401, "", ""},
		{"/redirect", http.Header{}, 301, "", "/gzip"},
		{"/redirect-loop", http.Header{}, 301, "", "/redirect-loop-2"},
		{"/redirect-loop-2", http.Header{}, 301, "", "/redirect-loop"},
	}
	for _, tt := range tests {
		resp, body := get(tt.path, tt.header)
		if resp.StatusCode != tt.status || body != tt.body || resp.Header.Get("Location") != tt.location {
			t.Errorf("GET %s %v: %d %q location %q, want %d %q location %q", tt.path, tt.header,
				resp.StatusCode, body, resp.Header.Get("Location"), tt.status, tt.body, tt.location)
		}
		if ct, ok := resp.Header["Content-Type"]; ok {
			t.Errorf("GET %s: Content-Type %q, want none", tt.path, ct)
		}
	}
}
