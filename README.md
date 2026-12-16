# pdfgen

HTML/CSS to PDF in pure Go. Built for print: page sizes and margins, running
headers and footers, counters, footnotes, bookmarks, tables that split across
pages, and tagged, accessible and archival PDF.

No browser, no external process. About 4 to 17 times faster than WeasyPrint
with less memory ([benchmarks](#benchmarks)).

## Quick start

### Command line

```sh
go install github.com/tomasweigenast/pdfgen/cmd/pdfgen@latest

pdfgen invoice.html invoice.pdf          # a file
pdfgen https://example.org/ example.pdf  # a URL
cat invoice.html | pdfgen - - > out.pdf  # standard input and output
pdfgen --pdf-variant pdf/a-3b --pdf-tags invoice.html invoice.pdf  # archival, accessible
```

Prebuilt binaries (macOS, Linux, Windows) are on
[GitHub Releases](https://github.com/tomasweigenast/pdfgen/releases), and there
is a container:

```sh
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" \
  ghcr.io/tomasweigenast/pdfgen input.html output.pdf
```

All options, exit codes and checksums: [docs/cli.md](docs/cli.md).

### Go library

```sh
go get github.com/tomasweigenast/pdfgen
```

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

`WritePDF` writes to any `io.Writer`, such as an HTTP response. `HTMLFromFile`,
`HTMLFromURL` and `HTMLFromReader` load other sources. More in
[docs/library.md](docs/library.md) and on
[pkg.go.dev](https://pkg.go.dev/github.com/tomasweigenast/pdfgen).

## Examples

Complete, runnable programs are in [examples/](examples): `go run ./examples/invoice`.
Sample output: [invoice](examples/invoice/invoice.pdf),
[PDF/A-3b with attachment](examples/archival/invoice.pdf),
[merged document](examples/merge/book.pdf).

### Invoice from a Go template

Fill an `html/template` and render the result
([examples/invoice](examples/invoice)):

```go
var page bytes.Buffer
if err := invoiceTemplate.Execute(&page, invoice); err != nil {
	return err
}
html, err := pdfgen.HTMLFromString(page.String())
if err != nil {
	return err
}
return html.WriteFile("invoice.pdf", pdfgen.Options{})
```

### Headers, footers and "Page N of M"

Page furniture is plain CSS, in the margin boxes of `@page`. A table header
repeats on every page the table spans:

```css
@page {
	size: A4;
	margin: 25mm 20mm;
	@top-left { content: "ACME Supplies"; font-weight: bold }
	@top-right { content: "Invoice 2026-0042" }
	@bottom-center { content: "Page " counter(page) " of " counter(pages) }
}
thead { display: table-header-group }
tr { break-inside: avoid }
h2 { break-before: page }
```

### Serve PDF files over HTTP

Share the fonts and the image cache between requests, restrict what documents
may fetch, and bound the time of each request
([examples/server](examples/server), [docs/server.md](docs/server.md)):

```go
fonts := pdfgen.NewFontConfiguration()
cache := pdfgen.NewCache()
fetcher := pdfgen.NewDefaultFetcher()
fetcher.AllowedProtocols = []string{"https", "data"} // no file: or http:

http.HandleFunc("POST /pdf", func(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	html, err := pdfgen.HTMLFromReader(http.MaxBytesReader(w, r.Body, 5<<20),
		pdfgen.WithFetcher(fetcher))
	if err != nil {
		http.Error(w, "cannot read the HTML", http.StatusBadRequest)
		return
	}
	opts := pdfgen.Options{FontConfig: fonts, Cache: cache}
	doc, err := html.RenderContext(ctx, opts)
	if err != nil {
		http.Error(w, "cannot render the HTML", http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	if err := doc.WritePDFContext(ctx, w, opts); err != nil {
		log.Print(err)
	}
})
```

### Archival, accessible PDF with attached data

A PDF/A-3b file, tagged for screen readers, that carries the machine-readable
invoice ([examples/archival](examples/archival)):

```go
data := pdfgen.AttachmentFromString(`{"number": "2026-0042", "total": 1250.00}`)
data.Name = "invoice.json"
data.Relationship = pdfgen.RelationshipData

err := html.WriteFile("invoice.pdf", pdfgen.Options{
	PDFVariant:  pdfgen.PDFA3B,
	PDFTags:     true,
	Attachments: []*pdfgen.Attachment{data},
})
```

### Combine documents

Render once, then write any selection of pages, from one document or several
([examples/merge](examples/merge)):

```go
var pages []*pdfgen.Page
for _, doc := range docs { // each from html.Render
	pages = append(pages, doc.Pages...)
}
err := docs[0].Copy(pages).WriteFile("book.pdf", pdfgen.Options{})
```

### Resources embedded in the binary

Serve stylesheets, images and fonts from a `go:embed` file system, or from
anywhere else, with a `Fetcher`
([examples/embedded-assets](examples/embedded-assets)):

```go
pdfgen.RegisterHierarchicalScheme("asset") // resolve style.css against asset:index.html
html, err := pdfgen.HTMLFromBytes(page,
	pdfgen.WithBaseURL("asset:index.html"),
	pdfgen.WithFetcher(embedFetcher{assets}))
```

### Command line

```sh
pdfgen -s print.css report.html report.pdf                 # extra user stylesheet
pdfgen -u https://example.org/docs/ page.html page.pdf     # resolve relative links
pdfgen --allowed-protocols https,data untrusted.html out.pdf  # restrict fetching
curl -s https://example.org/ | pdfgen -u https://example.org/ - - > page.pdf
pdfgen --compression-level 1 big.html big.pdf              # faster, larger file
pdfgen -a data.xml --attachment-relationship Data \
  --pdf-variant pdf/a-3b invoice.html invoice.pdf          # e-invoice
```

## Features

- **Print layout:** `@page` rules, named pages, the 16 margin boxes, page
  counters, running elements, footnotes, leaders, bleed and crop marks.
- **Modern CSS:** Flexbox, Grid, multi-column, variables, `color-mix()`,
  gradients, transforms, filters and masks, all as vectors. See
  [supported CSS](docs/css.md).
- **Text:** HarfBuzz shaping (ligatures, kerning, complex scripts, bidi),
  hyphenation, variable and color fonts, subset embedding.
- **Images:** PNG, JPEG, GIF, WebP, BMP, TIFF and a built-in SVG renderer.
- **PDF standards:** PDF/A (1b to 4f), PDF/UA (1, 2), PDF/X (1a, 3, 4, 5g),
  tagged PDF, form fields, attachments, XMP and ICC profiles.
- **Server friendly:** deterministic output, concurrent renders, context
  cancellation, a restrictive fetcher and resource limits. See
  [docs/server.md](docs/server.md).

## Benchmarks

Median of 5 runs on Linux (Debian 13, 4 vCPUs, 4 GB), same documents for
every tool. Wall time in seconds / peak memory in MiB.

| Document | pdfgen | WeasyPrint | Chromium | go-pdfkit |
|---|---|---|---|---|
| Long text (48 pages) | **0.41** / **61** | 1.74 / 83 | 0.88 / 118 | 0.07 / 67 ¹ |
| Large table (18 pages) | **0.17** / **61** | 1.92 / 129 | 0.87 / 117 | 0.10 / 94 ¹ |
| Flex and grid (9 pages) | **0.32** / **51** | 5.31 / 81 | 0.87 / 118 | 0.06 / 62 ¹ |
| Inline SVG (3 pages) | **0.08** / **55** | 0.79 / 98 | 0.83 / 119 | 26.3 / 95 |

¹ go-pdfkit implements a small part of CSS: it sets justified text ragged-right
and paginates the table and flex and grid documents differently (23 and 31
pages). Chromium starts a browser for each PDF.
Versions, all documents, PDF sizes and how to reproduce:
[docs/benchmarks.md](docs/benchmarks.md).

## Documentation

- [Command line](docs/cli.md): options, exit codes, Docker, downloads
- [Go library guide](docs/library.md): options, PDF standards, caching, fetchers, errors
- [Examples](examples): runnable programs (invoice, HTTP server, PDF/A, merging, embedded assets)
- [Supported CSS](docs/css.md), including what is not supported
- [Running pdfgen in a server](docs/server.md)
- [Security policy](SECURITY.md): threat model, limits, reporting

## Stability

The exported API of `pdfgen` and `pdfwriter` follows
[semantic versioning](https://semver.org). Exit codes and the first line of
`pdfgen --version` are stable; the text of warnings, errors and `--info` is not.
Output is deterministic: the same version and build, input and options write
the same bytes. A minor release may change the bytes. `CGO_ENABLED=0` is a
supported build (a Go shaper instead of HarfBuzz; files may differ slightly).
Packages under `internal/` are not API.

## Development

```sh
go test ./...
go vet ./...
staticcheck ./...
```

Pixel tests rasterize with Ghostscript (`gs`) and skip when it is not
installed.

## License

See [LICENSE](LICENSE) and [NOTICE](NOTICE). pdfgen includes a copy of the
[go-text/typesetting](https://github.com/go-text/typesetting) packages
(under `internal/gotext`) with their licenses and notices; see NOTICE.
