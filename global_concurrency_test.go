package pdfgen_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// The global logger and the hierarchical schemes can be changed while
// renderings run, which give the files of renderings running alone.
func TestGlobalStateChangesDuringRenderings(t *testing.T) {
	pdfgen.RestoreLogger(t)
	png, err := os.ReadFile(testutil.ResourcePath(t, "pattern.png"))
	if err != nil {
		t.Fatal(err)
	}
	// The custom scheme serves pattern.png for every path, so that the
	// image is found once its scheme resolves relative references.
	fetch := fetcherFunc(func(_ context.Context, url string, _ http.Header) (*pdfgen.Response, error) {
		if !strings.HasSuffix(url, "/images/pattern.png") {
			return nil, fmt.Errorf("unexpected URL %s", url)
		}
		return &pdfgen.Response{URL: url, Status: 200, MIMEType: "image/png", Body: io.NopCloser(bytes.NewReader(png))}, nil
	})
	const scheme = "pdfgen-concurrency-test"
	pdfgen.RegisterHierarchicalScheme(scheme)
	render := func() []byte {
		h, err := pdfgen.HTMLFromString(`<style>@page { size: 100px }</style><p style="color: rgb(1e9 0 0)">x<img src="images/pattern.png">`,
			pdfgen.WithFetcher(fetch), pdfgen.WithBaseURL(scheme+"://host/doc/index.html"))
		if err != nil {
			t.Error(err)
			return nil
		}
		var out bytes.Buffer
		if err := h.WritePDF(&out, pdfgen.Options{FontConfig: pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())}); err != nil {
			t.Error(err)
		}
		return out.Bytes()
	}
	want := render()
	if !bytes.Contains(want, []byte("/Subtype /Image")) {
		t.Fatal("the image of the custom scheme is missing")
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			pdfgen.SetLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))
			pdfgen.SetLogger(nil)
			pdfgen.RegisterHierarchicalScheme(fmt.Sprintf("%s-%d", scheme, i%16))
			pdfgen.RegisterHierarchicalScheme(scheme)
		}
	}()
	var renders sync.WaitGroup
	for range 8 {
		renders.Add(1)
		go func() {
			defer renders.Done()
			if got := render(); !bytes.Equal(got, want) {
				t.Error("the file differs from the one written alone")
			}
		}()
	}
	renders.Wait()
	close(stop)
	wg.Wait()
}
