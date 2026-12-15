package pdfgen_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Relative references resolve against the URLs of the custom scheme the
// fetcher below serves.
func init() { urls.RegisterHierarchicalScheme("pdfgen-custom") }

// fetchCustom serves a custom scheme and a few failures, and leaves every
// other URL to the default fetcher.
type fetchCustom struct {
	t       testing.TB
	pattern []byte
	next    pdfgen.Fetcher
}

func newFetchCustom(t testing.TB) *fetchCustom {
	t.Helper()
	pattern, err := os.ReadFile(testutil.ResourcePath(t, "pattern.png"))
	if err != nil {
		t.Fatal(err)
	}
	return &fetchCustom{t: t, pattern: pattern, next: pdfgen.NewDefaultFetcher()}
}

func fetchResponse(url, contentType, mimeType, charset string, body []byte) *pdfgen.Response {
	header := http.Header{}
	header.Set("Content-Type", contentType)
	return &pdfgen.Response{
		URL:      url,
		Status:   http.StatusOK,
		Header:   header,
		MIMEType: mimeType,
		Encoding: charset,
		Body:     readCloser(body),
	}
}

func readCloser(b []byte) *fetchBody { return &fetchBody{Reader: bytes.NewReader(b)} }

type fetchBody struct{ *bytes.Reader }

func (*fetchBody) Close() error { return nil }

func (f *fetchCustom) Fetch(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error) {
	switch {
	case strings.HasPrefix(url, "fatal:"):
		return nil, &urls.FatalError{URL: url, Err: errors.New("Fatal error")}
	case strings.Contains(url, "forbidden"):
		return nil, &urls.FatalError{URL: url, Err: errors.New("Forbidden URL")}
	case strings.HasPrefix(url, "bad:"):
		return nil, errors.New("Bad protocol")
	case url == "redirect:":
		return f.Fetch(ctx, "pdfgen-custom:foo/bar.css", headers)
	case url == "pdfgen-custom:foo/%C3%A9_%e9_pattern":
		return fetchResponse(url, "image/png", "image/png", "", f.pattern), nil
	case url == "pdfgen-custom:foo/bar.css":
		// "é" is the byte 0xE9 in ISO-8859-15.
		body := []byte("body { background: url(\xe9_%e9_pattern)")
		return fetchResponse(url, "text/css;charset=iso-8859-15", "text/css", "iso-8859-15", body), nil
	case url == "pdfgen-custom:foo/bar.no":
		return fetchResponse(url, "text/no", "text/no", "", []byte("body { background: red }")), nil
	}
	return f.next.Fetch(ctx, url, headers)
}

// fetchPatternStylesheet gives the 8px page with a 2px margin that frames
// pattern.png.
func fetchPatternStylesheet(base string) *pdfgen.CSS {
	return pdfgen.CSSFromString("@page{size:8px;margin:2px} body{font-size:0}", pdfgen.WithBaseURL(base))
}

func TestCustomFetcherServesEveryResource(t *testing.T) {
	pattern := testutil.ResourceURL(t, "pattern.png")
	tests := []struct{ name, html string }{
		{"relative image", `<body><img src="pattern.png">`},
		{"file URL", `<body><img src="` + pattern + `">`},
		{"file URL with a query", `<body><img src="` + pattern + `?ignored">`},
		{"custom scheme image", `<body><img src="pdfgen-custom:foo/é_%e9_pattern">`},
		{"custom scheme background", `<body style="background: url(pdfgen-custom:foo/é_%e9_pattern)">`},
		{"custom scheme list style", `<body><li style="list-style: inside url(pdfgen-custom:foo/é_%e9_pattern)">`},
		{"linked stylesheet", `<link rel=stylesheet href="pdfgen-custom:foo/bar.css"><body>`},
		{"redirecting stylesheet", `<link rel=stylesheet href="redirect:"><body>`},
		{"import string", `<style>@import "pdfgen-custom:foo/bar.css";</style><body>`},
		{"import url", `<style>@import url(pdfgen-custom:foo/bar.css);</style><body>`},
		{"import quoted url", `<style>@import url("pdfgen-custom:foo/bar.css");</style><body>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			base := testutil.ResourcePath(t, "dummy.html")
			h := fakeHTML(t, tt.html, pdfgen.WithFetcher(newFetchCustom(t)), pdfgen.WithBaseURL(base))
			png := writePNG(t, h, pdfgen.Options{Stylesheets: []*pdfgen.CSS{fetchPatternStylesheet(base)}}, 96)
			checkPNGPattern(t, png, "normal")
		})
	}
}

func TestDefaultFetcherServesRelativeImages(t *testing.T) {
	testutil.AssertNoLogs(t)
	base := testutil.ResourcePath(t, "dummy.html")
	h := fakeHTML(t, `<body><img src="pattern.png">`, pdfgen.WithFetcher(pdfgen.NewDefaultFetcher()), pdfgen.WithBaseURL(base))
	png := writePNG(t, h, pdfgen.Options{Stylesheets: []*pdfgen.CSS{fetchPatternStylesheet(base)}}, 96)
	checkPNGPattern(t, png, "normal")
}

// fetchReplacing answers every URL with "missing" in it with a body, though
// no such file exists.
type fetchReplacing struct {
	body []byte
	mime string
	next pdfgen.Fetcher
}

func (f fetchReplacing) Fetch(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error) {
	if strings.Contains(url, "missing") {
		return fetchResponse(url, f.mime, f.mime, "", f.body), nil
	}
	return f.next.Fetch(ctx, url, headers)
}

func TestFetcherBodyReplacesAMissingFile(t *testing.T) {
	for _, tt := range []struct{ name, mime string }{
		{"blue.jpg", "image/jpeg"},
		{"pattern.png", "image/png"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			body, err := os.ReadFile(testutil.ResourcePath(t, tt.name))
			if err != nil {
				t.Fatal(err)
			}
			fetcher := fetchReplacing{body: body, mime: tt.mime, next: pdfgen.NewDefaultFetcher()}
			h := fakeHTML(t, `<body><img src="missing/replaced`+filepath.Ext(tt.name)+`">`,
				pdfgen.WithFetcher(fetcher), pdfgen.WithBaseURL(testutil.ResourcePath(t, "dummy.html")))
			if out := writeFakePDF(t, h, pdfgen.Options{}); !bytes.Contains(out, []byte("/Subtype /Image")) {
				t.Error("the image from the response body was not embedded")
			}
		})
	}
}

// fetchFatal checks that err stops the rendering, with cause as the reason
// the fetcher gave.
func fetchFatal(t *testing.T, err error, cause string) {
	t.Helper()
	if err == nil {
		t.Fatal("no error")
	}
	var fatal *urls.FatalError
	if !errors.As(err, &fatal) {
		t.Fatalf("error %q is not fatal", err)
	}
	if !strings.Contains(fatal.Err.Error(), cause) {
		t.Errorf("fatal error caused by %q, want %q", fatal.Err, cause)
	}
}

func TestFatalErrorFromAUserStylesheet(t *testing.T) {
	testutil.AssertNoLogs(t)
	fetcher := newFetchCustom(t)

	// Fetching the stylesheet.
	_, err := pdfgen.CSSFromURL("file://forbidden.css", pdfgen.WithFetcher(fetcher))
	fetchFatal(t, err, "Forbidden URL")

	// Importing another one while rendering.
	h := fakeHTML(t, "abc", pdfgen.WithFetcher(fetcher))
	css := pdfgen.CSSFromString(`@import "file://forbidden.css"`, pdfgen.WithFetcher(fetcher))
	_, err = h.Render(pdfgen.Options{Stylesheets: []*pdfgen.CSS{css}})
	fetchFatal(t, err, "Forbidden URL")
}

func TestImageWithUnknownSchemeIsReported(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	h := fakeHTML(t, `<body><img src="custom:foo/bar">`, pdfgen.WithFetcher(newFetchCustom(t)))
	css := pdfgen.CSSFromString("@page { size: 8px; margin: 2px } body { font-size: 0 }")
	png := writePNG(t, h, pdfgen.Options{Stylesheets: []*pdfgen.CSS{css}}, 96)
	lines := logs.Lines()
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "ERROR: Failed to load image at 'custom:foo/bar'") {
		t.Errorf("logs: %q", lines)
	}
	checkPNGPattern(t, png, "blank")
}

func TestStylesheetOfUnsupportedType(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	h := fakeHTML(t, `<link rel=stylesheet href="pdfgen-custom:foo/bar.css">`+
		`<link rel=stylesheet href="pdfgen-custom:foo/bar.no"><body>`, pdfgen.WithFetcher(newFetchCustom(t)))
	writeFakePDF(t, h, pdfgen.Options{})
	lines := logs.Lines()
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "ERROR: Unsupported stylesheet type text/no") {
		t.Errorf("logs: %q", lines)
	}
}

func TestNonFatalFetchErrorIsReported(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	h := fakeHTML(t, `<link rel=stylesheet href="bad:foo/bar.no"><body>`, pdfgen.WithFetcher(newFetchCustom(t)))
	writeFakePDF(t, h, pdfgen.Options{})
	lines := logs.Lines()
	if len(lines) != 1 || !strings.Contains(lines[0], "Bad protocol") {
		t.Errorf("logs: %q", lines)
	}
}

func TestFatalFetchErrorStopsTheRender(t *testing.T) {
	testutil.AssertNoLogs(t)
	fetcher := newFetchCustom(t)
	for _, tt := range []struct{ name, html string }{
		{"link", `<link rel=stylesheet href="fatal:foo/bar.no"><body>`},
		{"image", `<body><img src="fatal:foo/bar.png">`},
		{"import", `<style>@import "fatal:foo/bar.css"</style><body>`},
		{"background", `<body style="background: url(fatal:foo/bar.png)">`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fakeHTML(t, tt.html, pdfgen.WithFetcher(fetcher)).Render(pdfgen.Options{})
			fetchFatal(t, err, "Fatal error")
		})
	}
}

func TestFailOnErrorsStopsTheRender(t *testing.T) {
	testutil.AssertNoLogs(t)
	fetcher := pdfgen.NewDefaultFetcher()
	fetcher.FailOnErrors = true
	h := fakeHTML(t, `<body><img src="unknown.png">`,
		pdfgen.WithFetcher(fetcher), pdfgen.WithBaseURL(testutil.ResourcePath(t, "dummy.html")))
	_, err := h.Render(pdfgen.Options{})
	if err == nil || !strings.Contains(err.Error(), "Error fetching") {
		t.Errorf("error: %v", err)
	}
	var fatal *urls.FatalError
	if !errors.As(err, &fatal) {
		t.Errorf("error %v is not fatal", err)
	}
}

// loopbackFetcher returns a default fetcher that may reach the test servers,
// which listen on the loopback address that NewDefaultFetcher refuses.
func loopbackFetcher() *pdfgen.DefaultFetcher {
	f := pdfgen.NewDefaultFetcher()
	f.BlockPrivateNetworks = false
	return f
}

func TestHTTPRendering(t *testing.T) {
	root := testutil.HTTPServer(t)
	link := `<link rel=stylesheet href="` + root + `/redirect">`

	t.Run("redirects are followed", func(t *testing.T) {
		testutil.AssertNoLogs(t)
		for _, path := range []string{"/gzip", "/redirect"} {
			h := withTestUA(t, func() (*pdfgen.HTML, error) {
				return pdfgen.HTMLFromURL(root+path, pdfgen.WithFetcher(loopbackFetcher()))
			})
			if _, err := h.Render(pdfgen.Options{}); err != nil {
				t.Errorf("%s: %v", path, err)
			}
		}
	})

	t.Run("a stylesheet without a type is reported", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		writeFakePDF(t, fakeHTML(t, link, pdfgen.WithFetcher(loopbackFetcher())), pdfgen.Options{})
		if lines := logs.Lines(); len(lines) != 1 || !strings.Contains(lines[0], "Unsupported stylesheet") {
			t.Errorf("logs: %q", lines)
		}
	})

	t.Run("without redirects", func(t *testing.T) {
		fetcher := loopbackFetcher()
		fetcher.AllowRedirects = false
		if _, err := pdfgen.HTMLFromURL(root+"/redirect", pdfgen.WithFetcher(fetcher)); err == nil || !strings.Contains(err.Error(), "301") {
			t.Errorf("error: %v", err)
		}
		logs := testutil.CaptureLogs(t)
		writeFakePDF(t, fakeHTML(t, link, pdfgen.WithFetcher(fetcher)), pdfgen.Options{})
		if lines := logs.Lines(); len(lines) != 1 || !strings.Contains(lines[0], "301") {
			t.Errorf("logs: %q", lines)
		}
	})

	t.Run("failing on errors", func(t *testing.T) {
		testutil.AssertNoLogs(t)
		fetcher := loopbackFetcher()
		fetcher.FailOnErrors = true
		h, err := pdfgen.HTMLFromURL(root+"/redirect", pdfgen.WithFetcher(fetcher))
		if err != nil {
			t.Fatal(err)
		}
		pdfgen.UseTestUA(t, h)
		if _, err := h.Render(pdfgen.Options{}); err != nil {
			t.Errorf("Render: %v", err)
		}
		_, err = fakeHTML(t, `<img src="`+root+`/bad">`, pdfgen.WithFetcher(fetcher)).Render(pdfgen.Options{})
		if err == nil || !strings.Contains(err.Error(), "Error fetching") || !urls.IsFatal(err) {
			t.Errorf("error: %v", err)
		}
	})

	t.Run("failing on errors without redirects", func(t *testing.T) {
		testutil.AssertNoLogs(t)
		fetcher := loopbackFetcher()
		fetcher.AllowRedirects = false
		fetcher.FailOnErrors = true
		_, err := pdfgen.HTMLFromURL(root+"/redirect", pdfgen.WithFetcher(fetcher))
		if err == nil || !strings.Contains(err.Error(), "Error fetching") || !urls.IsFatal(err) {
			t.Errorf("HTMLFromURL error: %v", err)
		}
		_, err = fakeHTML(t, link, pdfgen.WithFetcher(fetcher)).Render(pdfgen.Options{})
		if err == nil || !strings.Contains(err.Error(), "Error fetching") || !urls.IsFatal(err) {
			t.Errorf("Render error: %v", err)
		}
	})
}
