# Command line

Prebuilt binaries do not require Go; building from source needs Go 1.27 or later.

## Downloads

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

## Docker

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
be pinned; stable `latest`, minor and major aliases are also available.
Release candidates only receive their exact version tag.

## From source

```sh
go install github.com/tomasweigenast/pdfgen/cmd/pdfgen@latest
# or, from a checkout:
go build -o pdfgen ./cmd/pdfgen
```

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
| | `--compression-level N` | zlib level of the PDF streams, 1 (fastest, largest file) to 9 (slowest, smallest; the default) |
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
| | `--shaper SHAPER` | text shaping engine: `auto`, `harfbuzz` or `gotext`; see [Text shaping](library.md#text-shaping) |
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
