package pdfgen_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

// usage counts the goroutines of the process and the files it has open.
type usage struct {
	goroutines int
	// files is -1 where open files cannot be listed.
	files int
}

// openFiles returns the number of open file descriptors, or -1 on systems
// that do not list them in /dev/fd. Reading the folder opens one more, the
// same for every call.
func openFiles(t testing.TB) int {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return -1
	}
	entries, err := os.ReadDir("/dev/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func currentUsage(t testing.TB) usage {
	t.Helper()
	return usage{runtime.NumGoroutine(), openFiles(t)}
}

// checkReleased fails when, a few seconds after f returns, more goroutines run
// or more files are open than before f: the goroutines that a rendering
// starts end with it, and the files it opens are closed.
func checkReleased(t *testing.T, f func()) {
	t.Helper()
	before := currentUsage(t)
	f()
	var now usage
	for deadline := time.Now().Add(5 * time.Second); ; {
		runtime.GC()
		now = currentUsage(t)
		if now.goroutines <= before.goroutines && now.files <= before.files {
			return
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	var stacks strings.Builder
	_ = pprof.Lookup("goroutine").WriteTo(&stacks, 1)
	t.Errorf("%d goroutines and %d open files before, %d and %d after\n%s",
		before.goroutines, before.files, now.goroutines, now.files, stacks.String())
}

// fetcherFunc makes a Fetcher of a function.
type fetcherFunc func(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error)

func (f fetcherFunc) Fetch(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error) {
	return f(ctx, url, headers)
}

// shortWriter accepts n bytes, then fails.
type shortWriter struct{ n int }

var errWriterFull = errors.New("writer is full")

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) > w.n {
		k := w.n
		w.n = 0
		return k, errWriterFull
	}
	w.n -= len(p)
	return len(p), nil
}

// Renderings and writings, whether they succeed or fail, leave no goroutine
// running and no file open, with images and fonts cached on disk or not.
func TestRenderingsReleaseGoroutinesAndFiles(t *testing.T) {
	dir := t.TempDir()
	corrupt := filepath.Join(dir, "corrupt.jpg")
	if err := os.WriteFile(corrupt, append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), bytes.Repeat([]byte{7}, 64)...), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(testutil.ResourcePath(t, ""))))
	defer srv.Close()
	fontDir := filepath.Join(dir, "fonts")

	type run struct {
		name string
		// html gives the source; nil means concurrencyHTML.
		html    func(t *testing.T) *pdfgen.HTML
		options pdfgen.Options
		// writer is where the PDF goes; nil means a buffer.
		writer func() *shortWriter
		// fails tells that the rendering or the writing returns an error.
		fails bool
	}
	runs := []run{
		{name: "success"},
		{name: "fatal fetcher error", fails: true, html: func(t *testing.T) *pdfgen.HTML {
			fail := fetcherFunc(func(_ context.Context, url string, _ http.Header) (*pdfgen.Response, error) {
				return nil, &pdfgen.FatalError{URL: url, Err: errors.New("refused")}
			})
			h, err := pdfgen.HTMLFromString(`<p>x<img src="a.png">`, pdfgen.WithFetcher(fail), pdfgen.WithBaseURL("https://example.invalid/"))
			if err != nil {
				t.Fatal(err)
			}
			return h
		}},
		{name: "corrupt images", html: func(t *testing.T) *pdfgen.HTML {
			h, err := pdfgen.HTMLFromString(`<p>x<img src="corrupt.jpg"><img src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB">
				<img src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg'><rect width='10'">`,
				pdfgen.WithBaseURL(corrupt))
			if err != nil {
				t.Fatal(err)
			}
			return h
		}},
		{name: "cancelled context", html: func(t *testing.T) *pdfgen.HTML {
			base := pdfgen.NewDefaultFetcher()
			cancelled := fetcherFunc(func(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error) {
				ctx, cancel := context.WithCancel(ctx)
				cancel()
				return base.Fetch(ctx, url, headers)
			})
			h, err := pdfgen.HTMLFromString(`<link rel=stylesheet href="user.css"><p>x<img src="pattern.png"><img src="pattern.svg">`,
				pdfgen.WithFetcher(cancelled), pdfgen.WithBaseURL(srv.URL+"/"))
			if err != nil {
				t.Fatal(err)
			}
			return h
		}},
		{name: "http", html: func(t *testing.T) *pdfgen.HTML {
			h, err := pdfgen.HTMLFromString(`<link rel=stylesheet href="user.css"><p>x<img src="pattern.png"><img src="pattern.svg">`,
				pdfgen.WithBaseURL(srv.URL+"/"))
			if err != nil {
				t.Fatal(err)
			}
			return h
		}},
		{name: "failing finisher", fails: true, options: pdfgen.Options{
			Finisher: func(*pdfgen.Document, *pdfwriter.PDF) error { return errors.New("finisher failed") },
		}},
		{name: "failing writer", fails: true, writer: func() *shortWriter { return &shortWriter{n: 4096} }},
	}
	// The first rendering loads what is loaded once per process: the index
	// of the system fonts and the user agent stylesheets.
	if err := concurrencyHTML(t).WritePDF(&bytes.Buffer{}, pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
	for _, r := range runs {
		for _, disk := range []bool{false, true} {
			name := r.name
			if disk {
				name += "/disk cache"
			}
			t.Run(name, func(t *testing.T) {
				checkReleased(t, func() {
					opts := r.options
					opts.FontConfig = pdfgen.NewFontConfiguration()
					if disk {
						cache, err := pdfgen.NewDiskCache(filepath.Join(dir, "cache"))
						if err != nil {
							t.Fatal(err)
						}
						defer func() {
							if err := cache.Close(); err != nil {
								t.Error(err)
							}
						}()
						opts.Cache = cache
						opts.FontConfig = pdfgen.NewFontConfiguration(pdfgen.WithFontCacheDir(fontDir))
					}
					var h *pdfgen.HTML
					if r.html != nil {
						h = r.html(t)
					} else {
						h = concurrencyHTML(t)
					}
					var err error
					if r.writer != nil {
						err = h.WritePDF(r.writer(), opts)
					} else {
						err = h.WritePDF(&bytes.Buffer{}, opts)
					}
					if (err != nil) != r.fails {
						t.Errorf("error %v, want one: %v", err, r.fails)
					}
				})
			})
		}
	}
}

// Fetching a document or a stylesheet by URL leaves no connection open.
func TestSourcesFromURLReleaseConnections(t *testing.T) {
	srv := httptest.NewServer(http.FileServer(http.Dir(testutil.ResourcePath(t, ""))))
	defer srv.Close()
	checkReleased(t, func() {
		local := pdfgen.WithFetcher(loopbackFetcher())
		h, err := pdfgen.HTMLFromURL(srv.URL+"/doc1.html", local)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pdfgen.HTMLGuess(srv.URL+"/doc1.html", local); err != nil {
			t.Fatal(err)
		}
		css, err := pdfgen.CSSFromURL(srv.URL+"/user.css", local)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pdfgen.CSSGuess(srv.URL+"/sheet2.css", local); err != nil {
			t.Fatal(err)
		}
		opts := pdfgen.Options{Stylesheets: []*pdfgen.CSS{css}, FontConfig: pdfgen.NewFontConfiguration()}
		if err := h.WritePDF(&bytes.Buffer{}, opts); err != nil {
			t.Fatal(err)
		}
	})
}
