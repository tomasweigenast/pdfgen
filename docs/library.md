# Go library guide

```sh
go get github.com/tomasweigenast/pdfgen
```

The examples below are also in [`example_test.go`](../example_test.go), where
`go test` runs them. The [package documentation](https://pkg.go.dev/github.com/tomasweigenast/pdfgen)
describes every type and option.

## Render to a file or a writer

```go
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
if err := doc.WriteFile("hello.pdf", pdfgen.Options{}); err != nil {
	log.Fatal(err)
}
```

`HTMLFromFile`, `HTMLFromURL`, `HTMLFromReader`, `HTMLFromBytes` and
`HTMLGuess` (a URL or a path) load other sources. Source options set the base URL, the encoding, the
fetcher and the media type:

```go
doc, err := pdfgen.HTMLFromFile("page.html", pdfgen.WithBaseURL("https://example.org/"))
```

`WritePDF` writes to any `io.Writer`, such as an HTTP response:

```go
var buf bytes.Buffer
if err := doc.WritePDF(&buf, pdfgen.Options{}); err != nil {
	log.Fatal(err)
}
```

## Cancel or bound a rendering

`RenderContext`, `WritePDFContext`, `WriteFileContext`, `HTMLFromURLContext`
and the other `...Context` functions take a `context.Context`. Resources are
fetched with it, and the layout and the writing stop between pages once it is
done; the error then matches `context.Canceled` or
`context.DeadlineExceeded` with `errors.Is`:

```go
ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
defer cancel()
if err := doc.WritePDFContext(ctx, w, pdfgen.Options{}); err != nil {
	log.Print(err)
}
```

## Options

User stylesheets and the other options go in `Options`. Its zero value gives
the defaults; each field says whether it applies when the document is rendered,
when the PDF file is written, or both, and a call ignores the fields that do
not apply to it. Write `Options` literals with field names: new fields default
to their zero value, which keeps the earlier behavior.

```go
opts := pdfgen.Options{
	Stylesheets:    []*pdfgen.CSS{pdfgen.CSSFromString(`@page { size: A5 } body { font-size: 11pt }`)},
	OptimizeImages: true,         // recompress images losslessly
	JPEGQuality:    80,           // recompress JPEG images
	DPI:            150,          // scale down larger images
	Zoom:           1.25,         // scale the pages of the PDF file
	PDFVersion:     "1.7",        // version in the header of the file
	PDFIdentifier:  []byte("id"), // first element of the file identifier
}
```

`CompressionLevel` sets the zlib level of the PDF streams, from 1 to 9; zero
means 9. A low level takes less CPU time and writes a larger file; the same
level always writes the same bytes, and `UncompressedPDF` takes precedence.
Values outside 0 to 9 are an error.

Stylesheets can also come from files, URLs and bytes (`CSSFromFile`,
`CSSFromURL`, `CSSFromReader`, `CSSFromBytes`, `CSSGuess`). `PresentationalHints` turns attributes such as
`bgcolor` into styles, `FullFonts` and `Hinting` control font embedding, and a
`FontConfiguration` or a `CounterStyle` can be shared between renderings.

## Text shaping

`Shaper` (`--shaper`) chooses the engine that turns text into glyphs:
`ShaperAuto` (`auto`, the default) uses HarfBuzz when the build includes it and
the Go engine (`ShaperGoText`, `gotext`) otherwise. `ShaperHarfBuzz`
(`harfbuzz`) needs a build with cgo; in one without it, rendering fails with an
`*pdfgen.InputError`. An unknown value fails the same way.

The release binaries and the container image link HarfBuzz statically, so they
shape with `harfbuzz` by default. Builds without cgo (`CGO_ENABLED=0`, or
`go install` without a C toolchain) always shape with `gotext`.
The two engines give the same layout in nearly every case, but a PDF file from
a build with cgo and one from a build without it may differ slightly. The same
build with the same options always writes the same bytes.

## PDF standards

`PDFVariant` (`--pdf-variant`) writes a file for a PDF standard: it sets the
PDF version, adds the identification of the standard to the XMP metadata,
and adds the output intent and the other entries that the standard requires.

| Standard | Variants |
|---|---|
| PDF/A, archiving | `pdf/a-1b`, `pdf/a-2b`, `pdf/a-3b`, `pdf/a-2u`, `pdf/a-3u`, `pdf/a-4u`, `pdf/a-1a`, `pdf/a-2a`, `pdf/a-3a`, `pdf/a-4e`, `pdf/a-4f` |
| PDF/UA, accessibility | `pdf/ua-1`, `pdf/ua-2` |
| PDF/X, printing | `pdf/x-1a`, `pdf/x-3`, `pdf/x-4`, `pdf/x-5g` |

The PDF/UA variants and the PDF/A variants of level A tag the content, which
`PDFTags` (`--pdf-tags`) also does on its own: the file gets a structure tree
of headings, paragraphs, lists, tables, figures with their `alt` text, links
and form fields, and the language of the document from its `lang`
attribute. `PDFForms` (`--pdf-forms`) turns form controls into PDF form
fields, and so does `appearance: auto` on a control without it. Attachments
come from `Attachments` (`-a`) and from `<link rel=attachment>` and
`<a rel=attachment>` elements; PDF/A-3 and later give each one its
relationship to the document.

```go
data := pdfgen.AttachmentFromString(`{"order": 1}`)
data.Name = "order.json"
data.Relationship = "Data"
err := doc.WriteFile("order.pdf", pdfgen.Options{
	PDFVariant:  "pdf/a-3b",
	PDFTags:     true,
	PDFForms:    true,
	Attachments: []*pdfgen.Attachment{data},
})
```

Color profiles declared with `@color-profile` are embedded, and the output
intent of the file (`OutputIntent`, `--output-intent`) can be `srgb`,
`device-cmyk` or one of these profiles. `XMPMetadata` adds XML fragments to the
XMP metadata of the variants, and `CustomMetadata` stores the other `meta`
elements of the document in the PDF metadata.

The continuous integration checks sample documents with veraPDF in every
PDF/A and PDF/UA variant. A file can still break some rules of a standard,
depending on its content: form fields leave their appearance to the viewer,
images are interpolated unless `image-rendering` asks otherwise, PDF/A-1
files keep their transparency, and PDF/UA-2 asks for structure that the
HTML elements do not give, such as the numbering of lists.

## Thai, Lao, Khmer and Burmese

These scripts have no spaces between words, so lines can only be broken with a
dictionary. The `pdfgen` command includes the word lists. A program that uses
the library opts in by importing them (about 0.6 MB of data, loaded the first
time such text is laid out); without the import the text is one unbreakable
word:

```go
import _ "github.com/tomasweigenast/pdfgen/seadict"
```

## Render once, write many times, combine documents

`Render` lays out the pages and returns a `Document`, which can be written
several times, from several goroutines at once. Its pages give their size,
links, anchors and bookmarks, and `Copy` makes a document of some pages, even
pages of other documents:

```go
var pages []*pdfgen.Page
for _, doc := range docs { // documents returned by Render
	pages = append(pages, doc.Pages...)
}
combined := docs[0].Copy(pages)
if err := combined.WriteFile("combined.pdf", pdfgen.Options{}); err != nil {
	log.Fatal(err)
}
```

## Render many documents at once

Documents can be rendered at the same time, and one `Document` can be written
by several goroutines. What the renderings share decides how they behave:

- To keep memory low across a batch, share one `FontConfiguration`
  (`pdfgen.NewFontConfiguration()`, passed as `Options.FontConfig`). The fonts
  are loaded once, and the renderings and writings that share it take turns
  using it, so they do not overlap.
- For throughput, run a bounded pool of workers, each with a
  `FontConfiguration` of its own. Budget the resident memory of each worker
  for its pages and resources (images and fonts) as well as the fonts, and
  size the pool so the total fits your limit. Measure with your own documents.

Nothing in the API changes between the two. [Running pdfgen in a
server](server.md) says what else is safe to share and how to bound
concurrency, memory and time.

## Cache images between renderings

By default each rendering loads its own images. A `Cache` shared between
renderings, even concurrent ones, loads each image once; `NewDiskCache` keeps
the image data in a folder instead of memory:

```go
cache, err := pdfgen.NewDiskCache("cache")
if err != nil {
	log.Fatal(err)
}
defer cache.Close() // removes the files of the cache

err = doc.WriteFile("out.pdf", pdfgen.Options{Cache: cache})
```

## Change the PDF file before it is written

A `Finisher` receives the PDF file once every page, font and image has been
added, and can add objects with the types of package
[`pdfwriter`](https://pkg.go.dev/github.com/tomasweigenast/pdfgen/pdfwriter):

```go
finisher := func(doc *pdfgen.Document, pdf *pdfwriter.PDF) error {
	// Open the file on its first page, fitted in the window.
	pages, _ := pdf.Pages().Get("Kids")
	first := pages.(pdfwriter.Array)[0]
	pdf.Catalog().Set("OpenAction", pdfwriter.Array{first, pdfwriter.Name("Fit")})
	pdf.Info().Set("Subject", pdfwriter.Text("Signed document"))
	return nil
}
err := doc.WriteFile("signed.pdf", pdfgen.Options{Finisher: finisher})
```

## Serve resources yourself

Stylesheets, images and fonts are fetched by a `Fetcher`. `NewDefaultFetcher`
reads `file:`, `http:`, `https:` and `data:` URLs, with fields for the timeout,
TLS, headers, allowed protocols and redirects. An application can serve
resources from elsewhere, such as memory or a database:

```go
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
	return &pdfgen.Response{
		URL:      url,
		Status:   200,
		MIMEType: "text/css",
		Body:     io.NopCloser(strings.NewReader(content)),
	}, nil
}
```

```go
// Resolve relative references, such as style.css, against memory: URLs.
pdfgen.RegisterHierarchicalScheme("memory")

fetcher := memoryFetcher{
	files:    map[string]string{"style.css": `@page { size: A6 }`},
	fallback: pdfgen.NewDefaultFetcher(),
}
doc, err := pdfgen.HTMLFromString(`<link rel="stylesheet" href="style.css">`,
	pdfgen.WithBaseURL("memory:index.html"), pdfgen.WithFetcher(fetcher))
```

## Errors and warnings

`Render`, `WritePDF` and `WriteFile` return an error only when the document
cannot be rendered or written at all. Invalid or unsupported content is
skipped with a warning, the way browsers handle it. Warnings go to standard
error unless the application sets a logger, once, before rendering; a nil
logger discards them:

```go
pdfgen.SetLogger(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
```

The errors that a program can test are `*pdfgen.InputError` for an invalid
option, `pdfgen.ErrUninitialized` for a value not made by the functions of the
package, `*pdfgen.FatalError`, `*pdfgen.FetchError` and `*pdfgen.HTTPError` for
fetching, and the errors of a done context. Test them with `errors.As` and
`errors.Is`; the text of the messages may change in any version.

Renderings running at the same time can keep their warnings apart with
`Options.Logger`. The document keeps that logger for writing, unless the
options of the writing give another one:

```go
doc, err := html.Render(pdfgen.Options{Logger: requestLogger})
```
