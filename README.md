# pdfgen

HTML/CSS to PDF rendering engine written in pure Go.

pdfgen lays out HTML and CSS for paged media and writes PDF files. It targets print: page sizes and margins, margin boxes, running headers and footers, counters, footnotes, cross references and bookmarks.

Inspired by [WeasyPrint](https://github.com/Kozea/WeasyPrint).

> **Status:** usable for documents such as invoices, reports, books and tickets. Not supported yet: PDF/A, PDF/UA and PDF/X variants, tagged PDF, PDF forms, embedded attachments, XMP metadata, output intents and color profiles. The options for these features exist and fail with an error that names them.

## Features

- Pure Go, no cgo, deterministic output.
- HTML5 parsing, CSS 2.1 and the modules that matter for print:
  - Paged Media and Generated Content for Paged Media: `@page` rules and selectors, named pages, the 16 margin boxes, page counters, running elements, `string-set`, `target-counter`, footnotes, leaders, bleed and crop marks;
  - Fragmentation, including tables split across pages with repeated headers;
  - Flexbox, Grid and Multi-column layout;
  - Fonts 4 (`@font-face`, system fonts, OpenType features, variable fonts), Text 3 (hyphenation, line breaking, justification, bidirectional text), Colors 4/5, gradients, transforms and `@counter-style`.
- Text shaping with ligatures, kerning and complex scripts; color fonts (COLR, SVG and bitmap glyphs).
- Images: PNG, JPEG, GIF, WebP, BMP, TIFF and SVG, with a built-in SVG renderer.
- PDF output: subset fonts, links, named destinations, outlines, document metadata, optional image recompression and resolution limits.

## Quick start

Building from source requires Go 1.27 or later. Prebuilt binaries do not require Go.

### Downloads

Download archives and the checksum file from [GitHub Releases](https://github.com/tomasweigenast/pdfgen/releases).
Supported targets: macOS, Linux and Windows, each for AMD64 and ARM64. Extract
`pdfgen` (or `pdfgen.exe`) and put it on your PATH. Direct binaries use system or
document-provided fonts. Archives include third-party dictionary notices and
source data in `third-party/hyphenation`.

For example, verify an archive with the matching release checksum file (replace
`0.4.0` with the version you downloaded):

```sh
# Linux (checks downloaded files and skips other targets):
sha256sum --ignore-missing -c pdfgen_0.4.0_checksums.txt
# macOS (compare the result with the matching line in the checksum file):
shasum -a 256 pdfgen_0.4.0_darwin_arm64.tar.gz
```

```powershell
Get-FileHash .\pdfgen_0.4.0_windows_amd64.zip -Algorithm SHA256
# Compare with that filename in pdfgen_0.4.0_checksums.txt.
```

### Docker

The image at `ghcr.io/tomasweigenast/pdfgen` supports Linux AMD64 and ARM64 and
includes DejaVu fonts and CA certificates. It runs as non-root. Give the selected
user write permission to the mounted output directory:

```sh
docker run --rm \
  --user "$(id -u):$(id -g)" \
  -v "$PWD:/work" \
  ghcr.io/tomasweigenast/pdfgen:0.4.0 input.html output.pdf

cat input.html | docker run --rm -i \
  ghcr.io/tomasweigenast/pdfgen:0.4.0 - - > output.pdf
```

Mount additional fonts read-only at `/usr/share/fonts/custom`, for example
`-v "$PWD/fonts:/usr/share/fonts/custom:ro"`. Exact version tags and digests can
be pinned; stable `latest`, minor and (from 1.0) major aliases are also available.
Release candidates only receive their exact version tag.

### From source

```sh
go install github.com/tomasweigenast/pdfgen/cmd/pdfgen@latest
# or, from a checkout:
go build -o pdfgen ./cmd/pdfgen
```

## Command line

```sh
pdfgen invoice.html invoice.pdf          # a file
pdfgen https://example.org/ example.pdf  # a URL
cat invoice.html | pdfgen - - > out.pdf  # standard input and output
```

Relative references of standard input resolve against the current directory;
`-u` sets another base URL, and `-u ''` none.

Long options can be abbreviated as long as the abbreviation is unique
(`--no-http` for `--no-http-redirects`), take their value as the next argument
or after `=` (`--dpi=150`), and short options can be grouped (`-pq`) or take
their value attached (`-j80`). `pdfgen -h` lists them all:

| Group | Option | Meaning |
|---|---|---|
| | `-h`, `--help` | show the help and exit |
| | `-i`, `--info` | print information about the system and exit |
| | `--version` | print the version and exit |
| Rendering | `-s`, `--stylesheet STYLESHEET` | user stylesheet, a file path or a URL; repeatable |
| | `-a`, `--attachment ATTACHMENT` | file to embed in the PDF; repeatable (not supported yet) |
| | `--attachment-relationship RELATIONSHIP` | relationship of the next attachment, such as `Source` or `Data`; repeatable (not supported yet) |
| | `--pdf-identifier IDENTIFIER` | identifier of the PDF file |
| | `--pdf-variant VARIANT` | PDF standard to conform to, such as `pdf/a-3b` or `pdf/ua-1` (not supported yet) |
| | `--pdf-version VERSION` | version of the PDF format, such as `1.7` |
| | `--pdf-forms` | turn form controls into PDF form fields (not supported yet) |
| | `--pdf-tags` | tag the PDF for accessibility (not supported yet) |
| | `--uncompressed-pdf` | write the PDF without compressing it, to ease debugging |
| | `--xmp-metadata XMP` | XMP metadata file to embed; repeatable (not supported yet) |
| | `--custom-metadata` | store custom `meta` elements in the PDF metadata (not supported yet) |
| | `--output-intent INTENT` | `srgb`, `device-cmyk` or a color profile name (not supported yet) |
| | `-p`, `--presentational-hints` | turn presentational HTML attributes into styles |
| | `--optimize-images` | recompress images losslessly as tightly as possible |
| | `-j`, `--jpeg-quality QUALITY` | recompress JPEG images at this quality, 1 to 100 |
| | `-D`, `--dpi DPI` | highest resolution of images; larger ones are scaled down |
| | `--full-fonts` | embed whole font files instead of subsets |
| | `--hinting` | keep the hinting instructions of embedded fonts |
| | `-c`, `--cache-folder FOLDER` | keep the image cache in this folder, removed at the end |
| | `-z`, `--zoom FACTOR` | scale the pages of the PDF |
| HTML | `-e`, `--encoding ENCODING` | character encoding of the input |
| | `-m`, `--media-type TYPE` | media type that media queries match, `print` by default |
| | `-u`, `--base-url URL` | URL that relative references of the input resolve against |
| URL fetcher | `-t`, `--timeout SECONDS` | time limit of HTTP requests |
| | `--allowed-protocols PROTOCOLS` | only fetch URLs of these comma-separated protocols |
| | `--no-http-redirects` | do not follow HTTP redirects |
| | `--fail-on-http-errors` | stop at the first HTTP error |
| | `--http-header NAME:VALUE` | add a header to HTTP requests; repeatable |
| Logging | `-v`, `--verbose` | show warnings and the steps of the rendering |
| | `-d`, `--debug` | show debugging messages too |
| | `-q`, `--quiet` | hide every message |

Warnings about invalid or unsupported content, such as a broken declaration or
an image that cannot be loaded, go to standard error and do not stop the
conversion.

Exit status:

| Status | Meaning |
|---|---|
| 0 | the PDF was written (or `--help`, `--info`, `--version`) |
| 1 | the conversion failed, for example an input that cannot be read or an option that is not supported yet; nothing is written |
| 2 | the command line is wrong: an unknown option, a missing argument or an invalid value |

## Go library

```sh
go get github.com/tomasweigenast/pdfgen
```

The examples below are also in [`example_test.go`](example_test.go), where
`go test` runs them. The [package documentation](https://pkg.go.dev/github.com/tomasweigenast/pdfgen)
describes every type and option.

### Render to a file or a writer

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

`HTMLFromFile`, `HTMLFromURL`, `HTMLFromReader` and `HTMLGuess` (a URL or a
path) load other sources. Source options set the base URL, the encoding, the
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

### Options

User stylesheets and the other options go in `Options`. Its zero value gives
the defaults; each field says whether it applies when the document is rendered,
when the PDF file is written, or both.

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

Stylesheets can also come from files and URLs (`CSSFromFile`, `CSSFromURL`,
`CSSFromReader`, `CSSGuess`). `PresentationalHints` turns attributes such as
`bgcolor` into styles, `FullFonts` and `Hinting` control font embedding, and a
`FontConfiguration` or a `CounterStyle` can be shared between renderings.

### Render once, write many times, combine documents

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

### Cache images between renderings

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

### Change the PDF file before it is written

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

### Serve resources yourself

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

### Errors and warnings

`Render`, `WritePDF` and `WriteFile` return an error only when the document
cannot be rendered or written at all. Invalid or unsupported content is
skipped with a warning, the way browsers handle it. Warnings go to standard
error unless the application sets a logger, once, before rendering; a nil
logger discards them:

```go
pdfgen.SetLogger(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
```

## Development

```sh
go test ./...
go vet ./...
staticcheck ./...
```

Pixel tests rasterize with Ghostscript (`gs`) and skip when it is not installed.

## License

See [LICENSE](LICENSE) and [NOTICE](NOTICE).
