package pdfgen_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

// exampleDir returns a temporary directory for the files that the examples
// write, and a function that removes it.
func exampleDir() (string, func()) {
	dir, err := os.MkdirTemp("", "pdfgen-example")
	if err != nil {
		log.Fatal(err)
	}
	return dir, func() { os.RemoveAll(dir) }
}

// Render an HTML string to a PDF file.
func Example() {
	dir, cleanup := exampleDir()
	defer cleanup()
	path := filepath.Join(dir, "hello.pdf")

	doc, err := pdfgen.HTMLFromString(`
		<style>
			@page { size: A4; margin: 20mm }
			h1 { color: #1f4e79 }
		</style>
		<h1>Hello</h1>
		<p>Written by pdfgen.</p>`)
	if err != nil {
		log.Fatal(err)
	}
	if err := doc.WriteFile(path, pdfgen.Options{}); err != nil {
		log.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data[:8]))
	// Output: %PDF-1.7
}

// Write the PDF file to any io.Writer, such as an HTTP response.
func ExampleHTML_WritePDF() {
	doc, err := pdfgen.HTMLFromString(`<p>Invoice #1</p>`)
	if err != nil {
		log.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.WritePDF(&buf, pdfgen.Options{}); err != nil {
		log.Fatal(err)
	}
	fmt.Println(bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")))
	// Output: true
}

// Add user stylesheets and set the main options. Render lays out the pages
// with the options that apply to rendering, and WritePDF writes them with
// those that apply to the PDF file.
func ExampleOptions() {
	h, err := pdfgen.HTMLFromString(`<h1>Report</h1><p>Text.</p>`)
	if err != nil {
		log.Fatal(err)
	}
	opts := pdfgen.Options{
		Stylesheets:    []*pdfgen.CSS{pdfgen.CSSFromString(`@page { size: A5 } body { font-size: 11pt }`)},
		OptimizeImages: true,         // recompress images losslessly
		JPEGQuality:    80,           // recompress JPEG images
		DPI:            150,          // scale down larger images
		Zoom:           1.25,         // scale the pages of the PDF file
		PDFVersion:     "1.7",        // version in the header of the file
		PDFIdentifier:  []byte("id"), // first element of the file identifier
	}
	doc, err := h.Render(opts)
	if err != nil {
		log.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.WritePDF(&buf, opts); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d page of %.0fx%.0f px\n", len(doc.Pages), doc.Pages[0].Width, doc.Pages[0].Height)
	// Output: 1 page of 559x794 px
}

// Lay out documents once, then combine their pages and write the result.
// Write an archival PDF/A-3b file with tagged content, form fields and the
// data of the document attached.
func ExampleOptions_pdfVariant() {
	h, err := pdfgen.HTMLFromString(`<html lang="en">
		<title>Order</title>
		<h1>Order</h1>
		<form><label>Name <input name="name"></label></form>`)
	if err != nil {
		log.Fatal(err)
	}
	data := pdfgen.AttachmentFromString(`{"order": 1}`)
	data.Name = "order.json"
	data.Relationship = pdfgen.RelationshipData
	opts := pdfgen.Options{
		PDFVariant:  pdfgen.PDFA3B, // also sets the PDF version and an sRGB output intent
		PDFTags:     true,          // structure tree for assistive technologies
		PDFForms:    true,          // input elements become PDF form fields
		Attachments: []*pdfgen.Attachment{data},

		UncompressedPDF: true, // to find the entries below in the file
	}
	var buf bytes.Buffer
	if err := h.WritePDF(&buf, opts); err != nil {
		log.Fatal(err)
	}
	pdf := buf.Bytes()
	fmt.Println(string(pdf[:8]))
	for _, entry := range []string{"/StructTreeRoot", "/AcroForm", "/AFRelationship /Data", "/OutputIntents"} {
		fmt.Println(entry, bytes.Contains(pdf, []byte(entry)))
	}
	// Output:
	// %PDF-1.7
	// /StructTreeRoot true
	// /AcroForm true
	// /AFRelationship /Data true
	// /OutputIntents true
}

func ExampleDocument_Copy() {
	var docs []*pdfgen.Document
	for _, source := range []string{
		`<style>@page { size: A4 }</style><h1>Cover</h1>`,
		`<style>@page { size: A4 landscape }</style><p>First chapter</p>
		 <p style="break-before: page">Second page</p>`,
	} {
		h, err := pdfgen.HTMLFromString(source)
		if err != nil {
			log.Fatal(err)
		}
		doc, err := h.Render(pdfgen.Options{})
		if err != nil {
			log.Fatal(err)
		}
		docs = append(docs, doc)
	}

	var pages []*pdfgen.Page
	for _, doc := range docs {
		pages = append(pages, doc.Pages...)
	}
	combined := docs[0].Copy(pages)

	var buf bytes.Buffer
	if err := combined.WritePDF(&buf, pdfgen.Options{}); err != nil {
		log.Fatal(err)
	}
	for _, page := range combined.Pages {
		fmt.Printf("%.0fx%.0f\n", page.Width, page.Height)
	}
	// Output:
	// 794x1123
	// 1123x794
	// 1123x794
}

// Share a cache between renderings, keeping the images in a folder.
func ExampleNewDiskCache() {
	dir, cleanup := exampleDir()
	defer cleanup()

	cache, err := pdfgen.NewDiskCache(filepath.Join(dir, "cache"))
	if err != nil {
		log.Fatal(err)
	}
	defer cache.Close()

	for i := range 3 {
		doc, err := pdfgen.HTMLFromString(fmt.Sprintf(`<p>Page %d</p>`, i))
		if err != nil {
			log.Fatal(err)
		}
		path := filepath.Join(dir, fmt.Sprintf("out%d.pdf", i))
		if err := doc.WriteFile(path, pdfgen.Options{Cache: cache}); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println("done")
	// Output: done
}

// Add an object to the PDF file before it is written.
func ExampleFinisher() {
	doc, err := pdfgen.HTMLFromString(`<p>Signed</p>`)
	if err != nil {
		log.Fatal(err)
	}
	finisher := func(doc *pdfgen.Document, pdf *pdfwriter.PDF) error {
		// Open the file on its first page, fitted in the window.
		pages, _ := pdf.Pages().Get("Kids")
		first := pages.(pdfwriter.Array)[0]
		pdf.Catalog().Set("OpenAction", pdfwriter.Array{first, pdfwriter.Name("Fit")})
		pdf.Info().Set("Subject", pdfwriter.Text("Signed document"))
		return nil
	}
	var buf bytes.Buffer
	if err := doc.WritePDF(&buf, pdfgen.Options{Finisher: finisher, UncompressedPDF: true}); err != nil {
		log.Fatal(err)
	}
	fmt.Println(bytes.Contains(buf.Bytes(), []byte("/OpenAction [")))
	// Output: true
}

// memoryFetcher serves the resources of documents from memory, under the
// memory: scheme, and every other URL with the default fetcher.
type memoryFetcher struct {
	files    map[string]string
	fallback pdfgen.Fetcher
}

func (f memoryFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error) {
	name, ok := strings.CutPrefix(url, "memory:")
	if !ok {
		return f.fallback.Fetch(ctx, url, headers)
	}
	content, ok := f.files[name]
	if !ok {
		// Other errors are logged and the resource is skipped; this one
		// stops the rendering.
		return nil, &pdfgen.FatalError{URL: url, Err: errors.New("no such file")}
	}
	mime := "text/css"
	if strings.HasSuffix(name, ".svg") {
		mime = "image/svg+xml"
	}
	return &pdfgen.Response{
		URL:      url,
		Status:   200,
		MIMEType: mime,
		Body:     io.NopCloser(strings.NewReader(content)),
	}, nil
}

// Serve stylesheets, images and other resources from somewhere other than
// the file system and the network.
func ExampleFetcher() {
	// Resolve relative references, such as style.css, against memory: URLs.
	pdfgen.RegisterHierarchicalScheme("memory")

	fetcher := memoryFetcher{
		files: map[string]string{
			"style.css":      `@page { size: 100px; margin: 0 }`,
			"images/dot.svg": `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><circle cx="5" cy="5" r="5"/></svg>`,
		},
		fallback: pdfgen.NewDefaultFetcher(),
	}
	doc, err := pdfgen.HTMLFromString(
		`<link rel="stylesheet" href="style.css"><img src="images/dot.svg">`,
		pdfgen.WithBaseURL("memory:index.html"), pdfgen.WithFetcher(fetcher))
	if err != nil {
		log.Fatal(err)
	}
	rendered, err := doc.Render(pdfgen.Options{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(rendered.Pages[0].Width)

	missing, err := pdfgen.HTMLFromString(`<link rel="stylesheet" href="missing.css">`,
		pdfgen.WithBaseURL("memory:index.html"), pdfgen.WithFetcher(fetcher))
	if err != nil {
		log.Fatal(err)
	}
	_, err = missing.Render(pdfgen.Options{})
	var fatal *pdfgen.FatalError
	fmt.Println(errors.As(err, &fatal), fatal.URL)
	// Output:
	// 100
	// true memory:missing.css
}

// Give a rendering its own logger, so that renderings running at the same
// time keep their warnings apart. The document writes with the same logger.
func ExampleOptions_logger() {
	var warnings bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&warnings, &slog.HandlerOptions{Level: slog.LevelWarn})).With("request", 42)

	html, err := pdfgen.HTMLFromString(`<p style="color: not-a-color">Text</p>`)
	if err != nil {
		log.Fatal(err)
	}
	doc, err := html.Render(pdfgen.Options{Logger: logger})
	if err != nil {
		log.Fatal(err)
	}
	if err := doc.WritePDF(io.Discard, pdfgen.Options{}); err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Contains(warnings.String(), `"request":42`))
	// Output: true
}

// Receive the warnings about content that is skipped, here as JSON lines.
func ExampleSetLogger() {
	var warnings bytes.Buffer
	pdfgen.SetLogger(slog.New(slog.NewJSONHandler(&warnings, &slog.HandlerOptions{Level: slog.LevelWarn})))
	defer pdfgen.SetLogger(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))

	doc, err := pdfgen.HTMLFromString(`<p style="color: not-a-color">Text</p>`)
	if err != nil {
		log.Fatal(err)
	}
	if err := doc.WritePDF(io.Discard, pdfgen.Options{}); err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Contains(warnings.String(), `"level":"WARN"`))
	// Output: true
}

// Read an HTML file; relative references resolve against it.
func ExampleHTMLFromFile() {
	dir, cleanup := exampleDir()
	defer cleanup()
	page := filepath.Join(dir, "page.html")
	if err := os.WriteFile(filepath.Join(dir, "style.css"), []byte(`@page { size: 300px 200px }`), 0o644); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(page, []byte(`<link rel="stylesheet" href="style.css"><p>Hi`), 0o644); err != nil {
		log.Fatal(err)
	}
	h, err := pdfgen.HTMLFromFile(page)
	if err != nil {
		log.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%.0fx%.0f\n", doc.Pages[0].Width, doc.Pages[0].Height)
	// Output: 300x200
}

// Bound the time of a rendering and its writing with a context.
func ExampleHTML_RenderContext() {
	h, err := pdfgen.HTMLFromString(`<p>Report</p>`)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	doc, err := h.RenderContext(ctx, pdfgen.Options{})
	if err != nil {
		log.Fatal(err)
	}
	if err := doc.WritePDFContext(ctx, io.Discard, pdfgen.Options{}); err != nil {
		log.Fatal(err)
	}

	// A context that is done stops the work with its error.
	cancel()
	_, err = h.RenderContext(ctx, pdfgen.Options{})
	fmt.Println(errors.Is(err, context.Canceled))
	// Output: true
}

// Read the outline of a document, the tree of its bookmarks.
func ExampleDocument_Outline() {
	h, err := pdfgen.HTMLFromString(`<h1>Intro</h1><h2>Scope</h2><h1>Results</h1>`)
	if err != nil {
		log.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		log.Fatal(err)
	}
	var show func(nodes []pdfgen.BookmarkNode, indent string)
	show = func(nodes []pdfgen.BookmarkNode, indent string) {
		for _, n := range nodes {
			fmt.Printf("%s%s (page %d)\n", indent, n.Label, n.Page+1)
			show(n.Children, indent+"  ")
		}
	}
	show(doc.Outline(pdfgen.OutlineOptions{}), "")
	// Output:
	// Intro (page 1)
	//   Scope (page 1)
	// Results (page 1)
}

// Restrict what the documents may fetch, for HTML that you do not control.
func ExampleDefaultFetcher() {
	fetcher := pdfgen.NewDefaultFetcher()
	fetcher.AllowedProtocols = []string{"https", "data"} // no file: or http:
	fetcher.Timeout = 5 * time.Second
	// Private networks are refused unless AllowPrivateNetworks is set.

	h, err := pdfgen.HTMLFromString(`<img src="file:///etc/passwd"><p>Text`, pdfgen.WithFetcher(fetcher))
	if err != nil {
		log.Fatal(err)
	}
	pdfgen.SetLogger(nil) // discard the warning about the refused image
	defer pdfgen.SetLogger(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(doc.Pages))
	// Output: 1
}

// Share the fonts between renderings, and leave out the fonts installed on
// the system so that documents only use the fonts they declare.
func ExampleNewFontConfiguration() {
	fonts := pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())
	for _, source := range []string{`<p>One`, `<p>Two`} {
		h, err := pdfgen.HTMLFromString(source)
		if err != nil {
			log.Fatal(err)
		}
		if err := h.WritePDF(io.Discard, pdfgen.Options{FontConfig: fonts}); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println("done")
	// Output: done
}

// Tell an invalid option from other errors.
func ExampleInputError() {
	h, err := pdfgen.HTMLFromString(`<p>Text`)
	if err != nil {
		log.Fatal(err)
	}
	err = h.WritePDF(io.Discard, pdfgen.Options{PDFVariant: "pdf/z"})
	var input *pdfgen.InputError
	if errors.As(err, &input) {
		fmt.Println("invalid option:", input.Option)
	}
	// Output: invalid option: PDFVariant
}
