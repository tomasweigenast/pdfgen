package urls

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

// When private networks are blocked, the proxy of the environment is not
// used: the check would see the proxy and never the host it forwards to.
func TestBlockPrivateNetworksIgnoresTheEnvironmentProxy(t *testing.T) {
	var asked atomic.Int32
	defer func(p func(*http.Request) (*url.URL, error)) { envProxy = p }(envProxy)
	envProxy = func(*http.Request) (*url.URL, error) {
		asked.Add(1)
		return url.Parse("http://203.0.113.1:3128")
	}
	f := NewDefaultFetcher()
	if resp, err := f.Fetch(context.Background(), "http://10.0.0.1/x.png", nil); err == nil {
		resp.Body.Close()
		t.Fatal("a private address was fetched")
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the environment proxy was consulted %d times", n)
	}

	// Without the block, the environment decides as before.
	f = NewDefaultFetcher()
	f.BlockPrivateNetworks = false
	f.Timeout = 1
	if resp, err := f.Fetch(context.Background(), "http://10.0.0.1/x.png", nil); err == nil {
		resp.Body.Close()
	}
	if asked.Load() == 0 {
		t.Error("the environment proxy was not consulted without the block")
	}
}

// A proxy set on the fetcher is used even when it listens on a private
// address, and the hosts it is asked to reach are checked before the
// request is sent.
func TestBlockPrivateNetworksChecksTargetsThroughAProxy(t *testing.T) {
	var forwarded []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded = append(forwarded, r.URL.Host)
		io.WriteString(w, "via proxy")
	}))
	defer proxy.Close()
	proxyURL, _ := url.Parse(proxy.URL)

	f := NewDefaultFetcher()
	f.proxy = http.ProxyURL(proxyURL)
	for _, target := range []string{"http://127.0.0.1:1/", "http://10.1.2.3/", "http://169.254.169.254/latest/meta-data/", "http://[::1]/", "http://localhost/"} {
		if resp, err := f.Fetch(context.Background(), target, nil); err == nil {
			resp.Body.Close()
			t.Errorf("%s was fetched through the proxy", target)
		}
	}
	if len(forwarded) != 0 {
		t.Errorf("the proxy was asked for %v", forwarded)
	}

	resp, err := f.Fetch(context.Background(), "http://192.0.2.1/doc.css", nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "via proxy" || len(forwarded) != 1 || forwarded[0] != "192.0.2.1" {
		t.Errorf("public target: body %q, proxy asked for %v", body, forwarded)
	}
}
