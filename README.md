# pdfgen

HTML/CSS to PDF rendering engine written in pure Go.

pdfgen lays out HTML and CSS for paged media and writes PDF files. It targets print: page sizes and margins, margin boxes, running headers and footers, counters, footnotes, cross references and bookmarks.

> **Status:** usable for documents such as invoices, reports, books and tickets, including tagged, accessible and archival PDF files with forms and attachments.

## Features

- Pure Go, deterministic output; builds with cgo shape text with HarfBuzz (see [Text shaping](#text-shaping)).
- HTML5 parsing, CSS 2.1 and the modules that matter for print:
  - Paged Media and Generated Content for Paged Media: `@page` rules and selectors, named pages, the 16 margin boxes, page counters, running elements, `string-set`, `target-counter`, footnotes, leaders, bleed and crop marks;
  - Fragmentation, including tables split across pages with repeated headers;
  - Flexbox, Grid and Multi-column layout;
  - Fonts 4 (`@font-face`, system fonts, OpenType features, variable fonts), Text 3 (hyphenation, line breaking, justification, bidirectional text), Colors 4/5, gradients, transforms and `@counter-style`.
- Text shaping with ligatures, kerning and complex scripts; color fonts (COLR, SVG and bitmap glyphs).
- Images: PNG, JPEG, GIF, WebP, BMP, TIFF and SVG, with a built-in SVG renderer.
- PDF output: subset fonts (TrueType, CFF, CID-keyed CFF, variable fonts at their instance, bitmap fonts), links, named destinations, outlines, document metadata, optional image recompression and resolution limits.
- Tagged PDF for accessibility, PDF form fields from HTML form controls, embedded attachments, XMP metadata, ICC color profiles (`@color-profile`, `device-cmyk()`) and output intents.
- PDF/A (1b, 2b, 3b, 2u, 3u, 4u, 1a, 2a, 3a, 4e, 4f), PDF/UA (1, 2) and PDF/X (1a, 3, 4, 5g) variants; see [PDF standards](#pdf-standards).
- Fuzz-tested parsers and explicit resource limits; see [Untrusted documents](#untrusted-documents).

## Supported CSS

Besides CSS 2.1 and the print modules above, pdfgen supports these properties
and values. Declarations it cannot honor are ignored with a warning.

- **Grid:** `repeat(auto-fill, <fixed track list>)` and
  `repeat(auto-fit, <fixed track list>)` in `grid-template-columns` and
  `grid-template-rows`; `auto-fit` collapses the repeated tracks that hold no
  item, with their gaps. Line placement with named lines and occurrence counts
  (`name 2`, `name -1`, `span name 2`) and negative line numbers. `inline-grid`
  shrinks to the sum of its columns and aligns on the baseline of its first
  row. An axis keeps at most 10000 tracks.
- **Overflow:** `overflow-x`, `overflow-y` and the two-value `overflow`,
  including `clip`. In paged media `auto` and `scroll` clip like `hidden`.
- **Keywords and colors:** the `unset` keyword on every property, and
  `color-mix()` in `srgb`, `srgb-linear`, `oklab` and `oklch` (2 to 16 colors,
  nested at most 8 deep; other color spaces make the declaration invalid).
- **Intrinsic sizes:** `min-content`, `max-content`, `fit-content` and
  `fit-content(<length-percentage>)` for `width`, `min-width`, `max-width` and
  their logical forms. For `height` and its relatives they behave as `auto`.
  Tables, table cells and replaced elements treat them as `auto`.
- **Text wrapping:** `text-wrap`, `text-wrap-mode` and `text-wrap-style`.
  `balance` works on blocks of 2 to 10 lines; `stable` and `pretty` behave as
  `auto`. `white-space` also sets `text-wrap-mode`.
- **Text decoration:**
  - `text-shadow` lists of `<color>? && <length>{2,3}`, drawn under the text
    and its decorations, and under the text of the sibling text runs of the
    same box. Blur radii draw a Gaussian blur as vector soft masks, with no
    rasterizing; in PDF/A-1, PDF/X-1a and PDF/X-3, which forbid
    transparency, blurred shadows are drawn sharp and shadows with
    transparency are left out, with a warning. At most 32 shadows per list
    are drawn. Shadows of color glyphs are not drawn.
  - `text-emphasis` and its longhands: dot, circle, double-circle, triangle,
    sesame or a string character, over or under horizontal text. Marks take no
    line space, so add `line-height` or padding where they would overlap, and
    they are not extracted as text.
- **Effects:** `filter` lists of `blur()`, `drop-shadow()`, `brightness()`,
  `contrast()`, `grayscale()`, `invert()`, `opacity()`, `saturate()` and
  `sepia()`, applied in order to the composited element as vector groups,
  blend modes and soft masks, with nothing rasterized. `grayscale()`,
  `sepia()` and `saturate()` weigh the channels with the luminance of PDF
  blend modes, so their grays differ from browsers by a few levels.
  `hue-rotate()` is skipped with a warning, the rest of the list still
  applying. At most 16 functions of a list are drawn, and blurs nested in
  other blurs are left out (shadows drawn sharp) with a warning, as each blur
  makes readers paint its content up to 2048 times. `mask-image` layers
  (images, SVG, gradients, and `url(#id)` references to SVG `<mask>`
  elements of the document) composited by `mask-composite` (`add`,
  `subtract`, `intersect`, `exclude`), together with `mask-mode`,
  `mask-repeat`, `mask-position`, `mask-size`, `mask-origin`, `mask-clip`,
  the `mask` shorthand, `mask-border` and its longhands, and `mask-type` on
  `<mask>` elements. A `<mask>` reference draws its content over the border
  box with `maskUnits` and `maskContentUnits`; a reference to a missing
  element or to anything but a `<mask>` is a transparent layer, with a
  warning. At most 32 layers of a mask are drawn, a page holds at most 1024
  masks and effects nest at most 64 deep. `url()` filter references are
  ignored with a warning. Filters and masks are left out in PDF/A-1,
  PDF/X-1a and PDF/X-3.
- **Vertical writing:** `writing-mode: vertical-rl | vertical-lr` and
  `text-orientation: mixed | upright`, on the root element only (a different
  `writing-mode` on a descendant is ignored). Tables, flex, grid, floats and
  multi-column containers inside a vertical document are laid out
  horizontally and placed as an image, so they do not split across pages.
  Color glyphs are not drawn in vertical text.

```html
<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fill, 120px); gap: 8px }
  .badge { width: fit-content; color: color-mix(in oklab, red 30%, white) }
  h1 { text-wrap: balance; text-shadow: 1px 1px #0006; text-emphasis: filled dot }
  .stamp { filter: sepia(.8) drop-shadow(2px 2px 3px #0006); mask: linear-gradient(black, transparent), url(#holes) subtract }
</style>
```

## Stability

From 1.0 the exported API of the `pdfgen` and `pdfwriter` packages follows
[semantic versioning](https://semver.org): no breaking change before 2.0.
Deprecated names stay until the next major version. The exit codes and the
first line of `pdfgen --version` are stable as well; the text of warnings and
errors, and the output of `--info`, are not.

- PDF output is deterministic: the same version and build, with the same input
  and options, writes the same bytes, except where the file records the
  current time: PDF/X files without explicit dates and attachments that
  have no dates of their own. A minor release may change the bytes (layout
  fixes, new features, smaller files).
- `CGO_ENABLED=0` is a supported build and is tested on every release. The
  release binaries and the container are built with cgo, which shapes and
  subsets fonts with HarfBuzz; a build without cgo uses a Go engine, and its
  PDF files may differ slightly.
- Packages under `internal/` are not part of the API.

## Not supported

These are not implemented. A declaration that uses them is ignored with a
warning, unless noted:

- **Vertical writing:** `writing-mode` on anything but the root element,
  `text-orientation: sideways`, `text-combine-upright`, and `text-emphasis`
  in vertical text. Tables, flex, grid, floats and columns in a vertical
  document are not split across pages.
- **Right-to-left layout:** text is bidirectional and tables follow
  `direction`, but flex, grid, floats, margins and positioning are not
  mirrored.
- **`<ruby>` and MathML:** ruby annotations take no space and `<math>` is not
  laid out.
- **Grid:** `subgrid` (the template is treated as empty).
- **SVG:** `<foreignObject>` draws nothing; `url()` references to SVG filters
  are ignored.
- **Text:** `text-wrap: pretty` behaves as `auto`; `initial-letter` is
  ignored; `balance` does not apply to blocks of more than 10 lines or to
  blocks with floats; bold and italic are not synthesized when a family lacks
  them.
- **Colors:** `color-mix()` outside `srgb`, `srgb-linear`, `oklab` and `oklch`;
  out-of-gamut colors are clipped per channel, not mapped.
- **Filters:** `hue-rotate()`. Blurs nested in other blurs are drawn sharp,
  and filters and masks are left out in PDF/A-1, PDF/X-1a and PDF/X-3, which
  forbid transparency.
- **Shadows:** `text-shadow` on color glyphs such as emoji is not drawn.
- **Intrinsic sizes:** `min-content`, `max-content` and `fit-content` on
  tables and replaced elements, `stretch`, and keywords in `flex-basis`.
- **Other:** `overflow-clip-margin` and `all`.
- Servers: pdfgen has no HTTP server; see [Running pdfgen in a
  server](docs/server.md).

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

Long options are spelled in full (they cannot be abbreviated) and take their
value as the next argument or after `=` (`--dpi=150`); short options can be
grouped (`-pq`) or take their value attached (`-j80`). `-t 0` makes every HTTP
request fail at once, and `-j 0` is quality 1. pdfgen reads no environment
variable of its own. `pdfgen -h` lists the options:

| Group | Option | Meaning |
|---|---|---|
| | `-h`, `--help` | show the help and exit |
| | `-i`, `--info` | print information about the system and exit |
| | `--version` | print the version and exit |
| Rendering | `-s`, `--stylesheet STYLESHEET` | user stylesheet, a file path or a URL; repeatable |
| | `-a`, `--attachment ATTACHMENT` | file to embed in the PDF; repeatable |
| | `--attachment-relationship RELATIONSHIP` | relationship of the next attachment, such as `Source` or `Data`; repeatable |
| | `--pdf-identifier IDENTIFIER` | identifier of the PDF file |
| | `--pdf-variant VARIANT` | PDF standard to conform to, such as `pdf/a-3b` or `pdf/ua-1` |
| | `--pdf-version VERSION` | version of the PDF format, such as `1.7` |
| | `--pdf-forms` | turn form controls into PDF form fields |
| | `--pdf-tags` | tag the PDF for accessibility |
| | `--uncompressed-pdf` | write the PDF without compressing it, to ease debugging |
| | `--xmp-metadata XMP` | XMP metadata file to embed; repeatable |
| | `--custom-metadata` | store custom `meta` elements in the PDF metadata |
| | `--output-intent INTENT` | `srgb`, `device-cmyk` or a color profile name |
| | `-p`, `--presentational-hints` | turn presentational HTML attributes into styles |
| | `--optimize-images` | recompress images losslessly as tightly as possible |
| | `-j`, `--jpeg-quality QUALITY` | recompress JPEG images at this quality, 1 to 100 |
| | `-D`, `--dpi DPI` | highest resolution of images; larger ones are scaled down |
| | `--full-fonts` | embed whole font files instead of subsets |
| | `--hinting` | keep the hinting instructions of embedded fonts |
| | `-c`, `--cache-folder FOLDER` | keep the image cache in this folder, removed at the end |
| | `-z`, `--zoom FACTOR` | scale the pages of the PDF |
| | `--shaper SHAPER` | text shaping engine: `auto`, `harfbuzz` or `gotext`; see [Text shaping](#text-shaping) |
| HTML | `-e`, `--encoding ENCODING` | character encoding of the input |
| | `-m`, `--media-type TYPE` | media type that media queries match, `print` by default |
| | `-u`, `--base-url URL` | URL that relative references of the input resolve against |
| URL fetcher | `-t`, `--timeout SECONDS` | time limit of HTTP requests |
| | `--allowed-protocols PROTOCOLS` | only fetch URLs of these comma-separated protocols |
| | `--no-http-redirects` | do not follow HTTP redirects |
| | `--allow-private-networks` | allow connections to loopback, private and link-local addresses, refused by default |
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
| 1 | the conversion failed, for example an input or an XMP metadata file that cannot be read; nothing is written |
| 2 | the command line is wrong: an unknown option, a missing argument or an invalid value |
| 128 + n | interrupted by signal n (SIGINT or SIGTERM); no partial file is left |

These statuses and the first line of `--version` are stable; the text of the
messages and the output of `--info` may change in any version.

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

### Cancel or bound a rendering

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

### Options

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

Stylesheets can also come from files, URLs and bytes (`CSSFromFile`,
`CSSFromURL`, `CSSFromReader`, `CSSFromBytes`, `CSSGuess`). `PresentationalHints` turns attributes such as
`bgcolor` into styles, `FullFonts` and `Hinting` control font embedding, and a
`FontConfiguration` or a `CounterStyle` can be shared between renderings.

### Text shaping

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

### PDF standards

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

### Thai, Lao, Khmer and Burmese

These scripts have no spaces between words, so lines can only be broken with a
dictionary. The `pdfgen` command includes the word lists. A program that uses
the library opts in by importing them (about 0.6 MB of data, loaded the first
time such text is laid out); without the import the text is one unbreakable
word:

```go
import _ "github.com/tomasweigenast/pdfgen/seadict"
```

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

### Render many documents at once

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
server](docs/server.md) says what else is safe to share and how to bound
concurrency, memory and time.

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

## Untrusted documents

pdfgen is tested with malformed and hostile input. The parsers of HTML, CSS,
SVG, fonts, images and URLs have fuzz tests, about 70 in total, and the whole
pipeline is fuzzed with generated documents. A broken style sheet, font or
image logs a warning and the rendering goes on; it is not meant to take the
process down.

Input that would grow without bound meets a limit: nesting depth, `@import`
chains, `var()` substitution, table spans, grid tracks, SVG `<use>` expansion,
decoded image size, decompressed fonts, response bodies and the number of
pages, among others. Reaching a limit logs a warning and leaves out that part
of the document.

Fetching is restrictive by default:

- Connections to loopback, private and link-local addresses are refused; allow
  them with `--allow-private-networks` or the `AllowPrivateNetworks` field of
  `DefaultFetcher` to render documents served from such hosts. While they are
  refused, proxy environment variables are not used.
- Only a document whose base URL is a local `file:` URL can load `file:`
  URLs, with any fetcher; HTML from a string with no base URL, or from an
  `http(s)` URL, cannot. Name `file` in `--allowed-protocols` or in
  `DefaultFetcher.AllowedProtocols` to allow it for every document. Do not
  give untrusted HTML a local base URL (`WithBaseURL`, `-u`).
- Request headers are not sent to another origin after a redirect, and an
  https URL does not redirect to http.
- A rendering makes at most 10000 fetches (`data:` URLs and redirects are not
  counted) and fetches at most 4 GiB; the default fetcher limits a body to
  256 MiB. A rendering embeds at most 4096 `@font-face` rules and
  256 MiB of font data, and at most 256 instances of a variable font. The
  document is drawn up to a budget of about a million nodes, with filters and
  masks counted. Past a limit, that part of the document is left out with a
  warning.

To restrict the protocols further for HTML you do not control, use
`--allowed-protocols https,data`, or in Go:

```go
fetcher := pdfgen.NewDefaultFetcher()
fetcher.AllowedProtocols = []string{"https", "data"}
html, err := pdfgen.HTMLFromString(src, pdfgen.WithFetcher(fetcher))
```

The limits bound memory and time, but a large document still costs what it
costs, and the total time of a fetch or a render is not bounded by pdfgen.
Give renderings of untrusted input a memory limit and a deadline of your own;
see [Running pdfgen in a server](docs/server.md).

If a document crashes pdfgen or makes it use an unreasonable amount of memory
or time, please open an issue with the input. To report a way around the
fetcher restrictions or another vulnerability, see [SECURITY.md](SECURITY.md).

## Development

```sh
go test ./...
go vet ./...
staticcheck ./...
```

Pixel tests rasterize with Ghostscript (`gs`) and skip when it is not installed.

## License

See [LICENSE](LICENSE) and [NOTICE](NOTICE). pdfgen includes a copy of the
[go-text/typesetting](https://github.com/go-text/typesetting) packages
(under `internal/gotext`) with their licenses and notices; see NOTICE.
