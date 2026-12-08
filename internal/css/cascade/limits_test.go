package cascade_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// mapFetcher serves stylesheets from memory and counts the fetches. Past
// stop fetches it fails, so that a loop in the code under test ends.
type mapFetcher struct {
	mu    sync.Mutex
	files map[string]string
	gen   func(url string) (string, bool)
	count int
	stop  int
}

func (f *mapFetcher) Fetch(_ context.Context, url string, _ http.Header) (*urls.Response, error) {
	f.mu.Lock()
	f.count++
	over := f.count > f.stop
	f.mu.Unlock()
	if over {
		return nil, errors.New("too many fetches")
	}
	body, ok := f.files[url]
	if !ok && f.gen != nil {
		body, ok = f.gen(url)
	}
	if !ok {
		return nil, fmt.Errorf("not found: %s", url)
	}
	return &urls.Response{URL: url, Status: 200, MIMEType: "text/css", Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestImportCycleStops(t *testing.T) {
	f := &mapFetcher{stop: 2000, files: map[string]string{
		"http://x/a.css": `@import "b.css"; a{color:red}`,
		"http://x/b.css": `@import "a.css"; b{color:red}`,
	}}
	sheet, err := cascade.LoadStylesheet("http://x/a.css", &cascade.Environment{Fetcher: f}, false)
	if err != nil || sheet == nil {
		t.Fatalf("LoadStylesheet: %v", err)
	}
	if f.count > 8 {
		t.Errorf("a cycle of two sheets caused %d fetches", f.count)
	}
}

func TestImportSelfCycleStops(t *testing.T) {
	f := &mapFetcher{stop: 2000, files: map[string]string{
		"http://x/a.css": `@import "a.css"; a{color:red}`,
	}}
	if _, err := cascade.LoadStylesheet("http://x/a.css", &cascade.Environment{Fetcher: f}, false); err != nil {
		t.Fatal(err)
	}
	if f.count > 8 {
		t.Errorf("a self import caused %d fetches", f.count)
	}
}

func TestImportFanOutIsBounded(t *testing.T) {
	// Every sheet imports eight different sheets one level down: 8^6 loads
	// without a bound.
	f := &mapFetcher{stop: 100000, gen: func(url string) (string, bool) {
		var depth int
		var path string
		if _, err := fmt.Sscanf(url, "http://x/%d/", &depth); err != nil {
			depth = 0
		}
		path = strings.TrimPrefix(url, "http://x/")
		if depth >= 6 {
			return `p{color:red}`, true
		}
		var b strings.Builder
		for i := 0; i < 8; i++ {
			fmt.Fprintf(&b, "@import \"/%d/%s-%d.css\";\n", depth+1, strings.ReplaceAll(path, "/", "_"), i)
		}
		return b.String(), true
	}}
	if _, err := cascade.LoadStylesheet("http://x/0/root.css", &cascade.Environment{Fetcher: f}, false); err != nil {
		t.Fatal(err)
	}
	if f.count > 1100 {
		t.Errorf("fan-out caused %d fetches", f.count)
	}
}

func TestImportChainDepthIsBounded(t *testing.T) {
	f := &mapFetcher{stop: 100000, gen: func(url string) (string, bool) {
		var n int
		fmt.Sscanf(url, "http://x/c%d.css", &n)
		return fmt.Sprintf(`@import "c%d.css";`, n+1), true
	}}
	if _, err := cascade.LoadStylesheet("http://x/c0.css", &cascade.Environment{Fetcher: f}, false); err != nil {
		t.Fatal(err)
	}
	if f.count > 40 {
		t.Errorf("a chain of imports went %d deep", f.count)
	}
}

func timed(t *testing.T, limit time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("still running after %v", limit)
	}
}

func TestLongLayerNameIsCheap(t *testing.T) {
	name := strings.Repeat("a.", 20000) + "a"
	timed(t, 10*time.Second, func() {
		sheet := cascade.ParseStylesheet("@layer "+name+" { p{color:red} }", "http://x/", nil)
		if n := len(sheet.Layers()); n > 4096 {
			t.Errorf("%d layers", n)
		}
	})
}

func TestNestedLayersAreCheap(t *testing.T) {
	const depth = 3000
	css := strings.Repeat("@layer a{", depth) + "p{color:red}" + strings.Repeat("}", depth)
	timed(t, 10*time.Second, func() {
		sheet := cascade.ParseStylesheet(css, "http://x/", nil)
		if n := len(sheet.Layers()); n > 4096 {
			t.Errorf("%d layers", n)
		}
	})
}

func TestNestedMediaIsCheap(t *testing.T) {
	const depth = 5000
	css := strings.Repeat("@media print{", depth) + "p{color:red}" + strings.Repeat("}", depth)
	timed(t, 10*time.Second, func() { cascade.ParseStylesheet(css, "http://x/", nil) })
}

func TestColorProfilesAreBoundedPerDocument(t *testing.T) {
	const size = 1 << 20
	profile := make([]byte, size)
	profile[0], profile[1], profile[2], profile[3] = 0, byte(size>>16), 0, 0
	copy(profile[36:40], "acsp")
	f := &mapFetcher{stop: 10000, gen: func(string) (string, bool) { return string(profile), true }}
	var css strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&css, "@color-profile --p%d{src:url(http://x/p.icc);components:a}\n", i)
	}
	profiles := &cascade.ColorProfiles{}
	cascade.ParseStylesheet(css.String(), "http://x/", &cascade.Environment{Fetcher: f, ColorProfiles: profiles})
	if profiles.Len() == 0 {
		t.Fatal("no profile was kept: the test profile is not valid")
	}
	kept := 0
	for _, name := range profiles.Names() {
		kept += len(profiles.Get(name).Content)
	}
	if kept > 80<<20 {
		t.Errorf("%d profiles keep %d MiB", profiles.Len(), kept>>20)
	}
	if f.count > 100 {
		t.Errorf("%d profiles were fetched", f.count)
	}
}

// endlessFetcher serves a resource that never ends, and counts the bytes read.
type endlessFetcher struct {
	read  int64
	limit int64
}

func (f *endlessFetcher) Fetch(_ context.Context, url string, _ http.Header) (*urls.Response, error) {
	return &urls.Response{URL: url, Status: 200, MIMEType: "text/css", Body: io.NopCloser(f)}, nil
}

func (f *endlessFetcher) Read(p []byte) (int, error) {
	if f.read >= f.limit {
		return 0, errors.New("read past the test limit")
	}
	n := min(int64(len(p)), f.limit-f.read)
	for i := range p[:n] {
		p[i] = 'a'
	}
	f.read += n
	return int(n), nil
}

func TestStylesheetSizeIsBounded(t *testing.T) {
	f := &endlessFetcher{limit: 1 << 30}
	if _, err := cascade.LoadStylesheet("http://x/huge.css", &cascade.Environment{Fetcher: f}, false); err == nil {
		t.Error("an endless stylesheet was loaded")
	}
	if f.read > 64<<20 {
		t.Errorf("%d MiB of the stylesheet were read", f.read>>20)
	}
}
