package testutil

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// HTTPServer starts a local HTTP server for the fetching tests and returns
// its root URL, such as http://127.0.0.1:1234. It is closed when the test
// ends. Responses have no Content-Type header and these paths:
//
//   - /gzip serves "<html test=ok>" compressed with gzip when the request
//     accepts that encoding, and "<html test=accept-encoding-header-fail"
//     uncompressed otherwise;
//   - /auth serves "secret" when the Authorization header is exactly "auth",
//     and an empty 401 response otherwise;
//   - /redirect redirects to /gzip with a 301 response;
//   - /redirect-loop and /redirect-loop-2 redirect to each other.
func HTTPServer(t testing.TB) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(serveTestHTTP))
	t.Cleanup(srv.Close)
	return srv.URL
}

func serveTestHTTP(w http.ResponseWriter, r *http.Request) {
	// A nil Content-Type keeps net/http from sniffing one.
	w.Header()["Content-Type"] = nil
	switch r.URL.Path {
	case "/gzip":
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			_, _ = w.Write([]byte("<html test=accept-encoding-header-fail"))
			return
		}
		var body bytes.Buffer
		zw := gzip.NewWriter(&body)
		_, _ = zw.Write([]byte("<html test=ok>"))
		_ = zw.Close()
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(body.Bytes())
	case "/auth":
		if r.Header.Get("Authorization") != "auth" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("secret"))
	case "/redirect":
		redirect(w, "/gzip")
	case "/redirect-loop":
		redirect(w, "/redirect-loop-2")
	case "/redirect-loop-2":
		redirect(w, "/redirect-loop")
	default:
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// redirect answers with an empty 301 response to location.
func redirect(w http.ResponseWriter, location string) {
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusMovedPermanently)
}
