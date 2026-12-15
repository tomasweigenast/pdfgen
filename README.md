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
