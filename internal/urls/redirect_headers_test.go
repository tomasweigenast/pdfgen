package urls

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The headers that the caller adds are sent to the origin of the URL only:
// a redirect to another scheme, host or port drops them, so that an API
// key meant for one server does not reach the one it redirects to.
func TestFetchHTTPRedirectKeepsCustomHeadersOnTheirOrigin(t *testing.T) {
	seen := map[string]http.Header{}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen["other"] = r.Header.Clone()
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL+"/x", http.StatusFound)
		case "/here":
			http.Redirect(w, r, "/final", http.StatusFound)
		default:
			seen["same"] = r.Header.Clone()
		}
	}))
	defer srv.Close()

	f := loopbackFetcher()
	f.Header = http.Header{"X-Api-Key": {"k3y"}, "User-Agent": {"custom"}}
	call := http.Header{"X-Call": {"c4ll"}}
	for _, path := range []string{"/away", "/here"} {
		resp, err := f.Fetch(context.Background(), srv.URL+path, call)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if h := seen["other"]; h.Get("X-Api-Key") != "" || h.Get("X-Call") != "" || h.Get("User-Agent") != UserAgent {
		t.Errorf("other origin got X-Api-Key=%q X-Call=%q User-Agent=%q", h.Get("X-Api-Key"), h.Get("X-Call"), h.Get("User-Agent"))
	}
	if h := seen["same"]; h.Get("X-Api-Key") != "k3y" || h.Get("X-Call") != "c4ll" || h.Get("User-Agent") != "custom" {
		t.Errorf("same origin got X-Api-Key=%q X-Call=%q User-Agent=%q", h.Get("X-Api-Key"), h.Get("X-Call"), h.Get("User-Agent"))
	}
}

// A redirect from HTTPS to plain HTTP is refused: whatever the request
// carries would travel in clear text.
func TestFetchHTTPRedirectRefusesDowngrade(t *testing.T) {
	var reached bool
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/x", http.StatusFound)
	}))
	defer secure.Close()
	f := loopbackFetcher()
	f.TLSConfig = secure.Client().Transport.(*http.Transport).TLSClientConfig
	if resp, err := f.Fetch(context.Background(), secure.URL, nil); err == nil {
		resp.Body.Close()
		t.Error("a redirect from https to http was followed")
	}
	if reached {
		t.Error("the plain HTTP server was reached")
	}
}
