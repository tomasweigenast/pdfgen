package pdfgen_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// opener opens a source of type T in each of the ways the API offers.
type opener[T any] struct {
	file   func(string, ...pdfgen.SourceOption) (T, error)
	url    func(string, ...pdfgen.SourceOption) (T, error)
	reader func(io.Reader, ...pdfgen.SourceOption) (T, error)
	guess  func(string, ...pdfgen.SourceOption) (T, error)
	string func(string, ...pdfgen.SourceOption) (T, error)
}

var htmlOpener = opener[*pdfgen.HTML]{
	file:   pdfgen.HTMLFromFile,
	url:    pdfgen.HTMLFromURL,
	reader: pdfgen.HTMLFromReader,
	guess:  pdfgen.HTMLGuess,
	string: pdfgen.HTMLFromString,
}

var cssOpener = opener[*pdfgen.CSS]{
	file:   pdfgen.CSSFromFile,
	url:    pdfgen.CSSFromURL,
	reader: pdfgen.CSSFromReader,
	guess:  pdfgen.CSSGuess,
	string: func(s string, o ...pdfgen.SourceOption) (*pdfgen.CSS, error) {
		return pdfgen.CSSFromString(s, o...), nil
	},
}

// namedReader is a reader with a file name, as an opened file has.
type namedReader struct {
	io.Reader
	name string
}

func (r namedReader) Name() string { return r.name }

// testdataDir returns the directory holding testdata/resources.
func testdataDir(t *testing.T) string {
	return filepath.Dir(filepath.Dir(testutil.ResourcePath(t, "x")))
}

// testResource opens the resource called name from every kind of source
// and checks each result. The encoding, when not empty, is forced on the
// sources that are read as bytes; baseURL, when not empty, is given to the
// sources that do not choose their own.
func testResource[T any](t *testing.T, o opener[T], name, encoding, baseURL string, check func(*testing.T, T)) {
	t.Helper()
	abs := testutil.ResourcePath(t, name)
	relative := filepath.Join("resources", name)
	var encodingOption []pdfgen.SourceOption
	if encoding != "" {
		encodingOption = append(encodingOption, pdfgen.WithEncoding(encoding))
	}
	options := encodingOption
	if baseURL != "" {
		options = append(options[:len(options):len(options)], pdfgen.WithBaseURL(baseURL))
	}
	content, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	decoded := content
	if encoding != "" {
		enc, err := htmlindex.Get(encoding)
		if err != nil {
			t.Fatal(err)
		}
		if decoded, err = enc.NewDecoder().Bytes(content); err != nil {
			t.Fatal(err)
		}
	}

	open := func(path string) *os.File {
		t.Helper()
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	tests := []struct {
		name     string
		relative bool
		open     func(t *testing.T) (T, error)
	}{
		{"absolute path", false, func(*testing.T) (T, error) { return o.file(abs, options...) }},
		{"guessed absolute path", false, func(*testing.T) (T, error) { return o.guess(abs, options...) }},
		{"file URL", false, func(*testing.T) (T, error) { return o.url(fileURL(abs), options...) }},
		{"guessed file URL", false, func(*testing.T) (T, error) { return o.guess(fileURL(abs), options...) }},
		{"opened file", false, func(*testing.T) (T, error) { return o.reader(open(abs), options...) }},
		{"relative path", true, func(*testing.T) (T, error) { return o.file(relative, options...) }},
		{"guessed relative path", true, func(*testing.T) (T, error) { return o.guess(relative, options...) }},
		{"bytes with relative base", true, func(*testing.T) (T, error) {
			withBase := append(encodingOption[:len(encodingOption):len(encodingOption)], pdfgen.WithBaseURL(relative))
			return o.reader(bytes.NewReader(content), withBase...)
		}},
		{"decoded file", true, func(*testing.T) (T, error) {
			return o.reader(namedReader{bytes.NewReader(decoded), relative})
		}},
		{"decoded string with relative base", true, func(*testing.T) (T, error) {
			return o.string(string(decoded), pdfgen.WithBaseURL(relative))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.relative {
				t.Chdir(testdataDir(t))
			}
			got, err := tt.open(t)
			if err != nil {
				t.Fatal(err)
			}
			check(t, got)
		})
	}
}

// checkDoc1 checks that a parsed HTML document looks like
// testdata/resources/doc1.html.
func checkDoc1(t *testing.T, h *pdfgen.HTML, hasBaseURL bool) {
	t.Helper()
	doc := pdfgen.ParsedDocument(h)
	root := doc.Root
	if root.LocalName() != "html" {
		t.Fatalf("root is %q", root.LocalName())
	}
	var names []string
	for _, child := range root.Children() {
		names = append(names, child.LocalName())
	}
	if got := strings.Join(names, " "); got != "head body" {
		t.Fatalf("root children: %s", got)
	}
	body := root.Children()[1]
	names = nil
	for _, child := range body.Children() {
		names = append(names, child.LocalName())
	}
	if got := strings.Join(names, " "); got != "h1 p ul div" {
		t.Fatalf("body children: %s", got)
	}
	if got := body.Children()[0].ChildText(); got != "Typesetter test document (with Ünicōde)" {
		t.Errorf("heading text = %q", got)
	}
	if !hasBaseURL {
		if doc.BaseURL != "" {
			t.Errorf("base URL = %q, want none", doc.BaseURL)
		}
		return
	}
	url := urls.Join(doc.BaseURL, "pattern.png")
	if !strings.HasPrefix(url, "file:") || !strings.HasSuffix(url, "testdata/resources/pattern.png") {
		t.Errorf("pattern.png resolves to %q", url)
	}
}

func TestHTMLFromEverySource(t *testing.T) {
	testutil.AssertNoLogs(t)
	check := func(t *testing.T, h *pdfgen.HTML) { checkDoc1(t, h, true) }
	t.Run("UTF-8", func(t *testing.T) {
		testResource(t, htmlOpener, "doc1.html", "", "", check)
	})
	t.Run("UTF-16BE", func(t *testing.T) {
		testResource(t, htmlOpener, "doc1_UTF-16BE.html", "UTF-16BE", "", check)
	})
}

func TestHTMLBaseURL(t *testing.T) {
	testutil.AssertNoLogs(t)
	relative := filepath.Join("resources", "doc1.html")
	t.Run("relative base for every source", func(t *testing.T) {
		t.Chdir(testdataDir(t))
		testResource(t, htmlOpener, "doc1.html", "", relative,
			func(t *testing.T, h *pdfgen.HTML) { checkDoc1(t, h, true) })
	})

	t.Chdir(testdataDir(t))
	content, err := os.ReadFile(relative)
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	checkDoc1(t, fakeHTML(t, source, pdfgen.WithBaseURL(relative)), true)
	checkDoc1(t, fakeHTML(t, source), false)
	withBase := strings.Replace(source, "<meta", `<base href="resources/"><meta`, 1)
	checkDoc1(t, fakeHTML(t, withBase, pdfgen.WithBaseURL(".")), true)
	withEmptyBase := strings.Replace(source, "<meta", "<base><meta", 1)
	checkDoc1(t, fakeHTML(t, withEmptyBase), false)
}

// checkUTF8TestCSS checks that a stylesheet looks like
// testdata/resources/utf8-test.css.
func checkUTF8TestCSS(t *testing.T, css *pdfgen.CSS) {
	t.Helper()
	style := pdfgen.BeforeHeading(t, css)
	if style == nil {
		t.Fatal("h1::before has no style")
	}
	content := style.Content()
	if len(content.Items) != 1 || content.Items[0].Type != "string" || content.Items[0].Args[0] != "I\u00a0løvë Unicode" {
		t.Errorf("content = %+v", content)
	}
	images := style.BackgroundImage()
	if len(images) != 1 || images[0].Type != "url" {
		t.Fatalf("background-image = %+v", images)
	}
	if url := images[0].URL; !strings.HasPrefix(url, "file:") || !strings.HasSuffix(url, "testdata/resources/pattern.png") {
		t.Errorf("background image URL = %q", url)
	}
}

func TestCSSFromEverySource(t *testing.T) {
	testutil.AssertNoLogs(t)
	t.Run("UTF-8", func(t *testing.T) {
		testResource(t, cssOpener, "utf8-test.css", "", "", checkUTF8TestCSS)
	})
	t.Run("latin1", func(t *testing.T) {
		testResource(t, cssOpener, "latin1-test.css", "latin1", "", checkUTF8TestCSS)
	})
}

func TestCSSBaseURLAsRelativePath(t *testing.T) {
	testutil.AssertNoLogs(t)
	t.Chdir(testdataDir(t))
	path := filepath.Join("resources", "utf8-test.css")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	checkUTF8TestCSS(t, pdfgen.CSSFromString(string(content), pdfgen.WithBaseURL(path)))
}

const (
	patternHTML = `<body><img src=pattern.png>`
	patternCSS  = `
        @page { margin: 2px; size: 8px }
        body { margin: 0; font-size: 0 }
        img { image-rendering: pixelated }

        @media screen { img { transform: rotate(-90deg) } }
    `
)

// chunkWriter records each write separately, as a file object written in
// parts.
type chunkWriter struct{ chunks [][]byte }

func (w *chunkWriter) Write(p []byte) (int, error) {
	w.chunks = append(w.chunks, bytes.Clone(p))
	return len(p), nil
}

func TestRenderThroughEveryOutput(t *testing.T) {
	testutil.AssertNoLogs(t)
	baseURL := testutil.ResourcePath(t, "dummy.html")
	h := fakeHTML(t, patternHTML, pdfgen.WithBaseURL(baseURL))
	css := pdfgen.CSSFromString(patternCSS)
	opts := pdfgen.Options{Stylesheets: []*pdfgen.CSS{css}}

	pngBytes := writePNG(t, h, opts, 96)
	pdfBytes := writeFakePDF(t, h, opts)
	if !bytes.HasPrefix(pngBytes, []byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("PNG starts with %q", pngBytes[:8])
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF")) {
		t.Errorf("PDF starts with %q", pdfBytes[:4])
	}
	checkPNGPattern(t, pngBytes, "normal")

	if again := writePNG(t, h, opts, 96); !bytes.Equal(again, pngBytes) {
		t.Error("a second PNG differs from the first")
	}
	var chunks chunkWriter
	if err := h.WritePDF(&chunks, pdfgen.Options{Stylesheets: opts.Stylesheets, UncompressedPDF: true}); err != nil {
		t.Fatal(err)
	}
	if got := bytes.Join(chunks.chunks, nil); !bytes.HasPrefix(got, []byte("%PDF")) {
		t.Errorf("PDF written in parts starts with %q", got[:min(4, len(got))])
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "1.pdf")
	if err := h.WriteFile(path, pdfgen.Options{Stylesheets: opts.Stylesheets, UncompressedPDF: true}); err != nil {
		t.Fatal(err)
	}
	assertFileStartsWith(t, path, "%PDF")

	path = filepath.Join(dir, "2.pdf")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.WritePDF(f, pdfgen.Options{Stylesheets: opts.Stylesheets, UncompressedPDF: true}); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	assertFileStartsWith(t, path, "%PDF")
}

func assertFileStartsWith(t *testing.T, path, prefix string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte(prefix)) {
		t.Errorf("%s starts with %q, want %q", filepath.Base(path), data[:min(len(prefix), len(data))], prefix)
	}
}

func TestRenderAtDoubleResolution(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := fakeHTML(t, patternHTML, pdfgen.WithBaseURL(testutil.ResourcePath(t, "dummy.html")))
	opts := pdfgen.Options{Stylesheets: []*pdfgen.CSS{pdfgen.CSSFromString(patternCSS)}}
	checkPNGPattern(t, writePNG(t, h, opts, 192), "x2")
}

func TestStylesheetMediaType(t *testing.T) {
	testutil.AssertNoLogs(t)
	baseURL := testutil.ResourcePath(t, "dummy.html")
	h := fakeHTML(t, patternHTML, pdfgen.WithBaseURL(baseURL))
	screenCSS := pdfgen.CSSFromString(patternCSS, pdfgen.WithMediaType("screen"))
	rotated := writePNG(t, h, pdfgen.Options{Stylesheets: []*pdfgen.CSS{screenCSS}}, 96)
	checkPNGPattern(t, rotated, "rotated")

	fromReader, err := pdfgen.CSSFromReader(strings.NewReader(patternCSS))
	if err != nil {
		t.Fatal(err)
	}
	screen := fakeHTML(t, patternHTML, pdfgen.WithBaseURL(baseURL), pdfgen.WithMediaType("screen"))
	if got := writePNG(t, screen, pdfgen.Options{Stylesheets: []*pdfgen.CSS{fromReader}}, 96); !bytes.Equal(got, rotated) {
		t.Error("a stylesheet read from a reader for a screen document does not rotate the image")
	}
	inline := fakeHTML(t, "<style>"+patternCSS+"</style>"+patternHTML,
		pdfgen.WithBaseURL(baseURL), pdfgen.WithMediaType("screen"))
	if got := writePNG(t, inline, pdfgen.Options{}, 96); !bytes.Equal(got, rotated) {
		t.Error("an inline stylesheet of a screen document does not rotate the image")
	}
}

func TestUnicodeFileNames(t *testing.T) {
	testutil.AssertNoLogs(t)
	const source = `
        <style>
            @page { margin: 2px; size: 8px }
            html { background: #00f; }
            body { background: #f00; width: 1px; height: 1px }
        </style>
        <body>
    `
	pngBytes := writePNG(t, fakeHTML(t, source), pdfgen.Options{}, 96)
	checkPNGPattern(t, pngBytes, "normal")
	name := "Unicödé"
	if runtime.GOOS == "darwin" {
		name = "Unicödé" // NFD, as the file system stores it
	}

	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile(name, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("directory holds %v, want only %q", entries, name)
	}
	listed := entries[0].Name()

	guessed := withTestUA(t, func() (*pdfgen.HTML, error) { return pdfgen.HTMLGuess(name) })
	if got := writePNG(t, guessed, pdfgen.Options{}, 96); !bytes.Equal(got, pngBytes) {
		t.Error("the document guessed from its name renders differently")
	}
	fromFile := withTestUA(t, func() (*pdfgen.HTML, error) { return pdfgen.HTMLFromFile(listed) })
	if got := writePNG(t, fromFile, pdfgen.Options{}, 96); !bytes.Equal(got, pngBytes) {
		t.Error("the document opened from its listed name renders differently")
	}

	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir("."); len(entries) != 0 {
		t.Fatalf("directory still holds %v", entries)
	}
	if err := os.WriteFile(name, writePNG(t, fakeHTML(t, source), pdfgen.Options{}, 96), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(listed); err != nil || !bytes.Equal(got, pngBytes) {
		t.Errorf("the PNG file written under the Unicode name differs (%v)", err)
	}
}
