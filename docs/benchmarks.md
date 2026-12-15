# Benchmarks

pdfgen against other HTML-to-PDF tools on the six documents in
[`testdata/bench`](../testdata/bench). Lower is better in every column.

Machine: Debian 13 in Docker on an x86_64 virtual machine with 4 vCPUs and
4 GB of RAM. pdfgen is built from commit `e57f05a` like the release binaries
(static, musl, HarfBuzz through cgo), with Go 1.27.5. Each cell is the median of
5 runs after one warm-up run, with GNU `time`. Fonts are DejaVu and Liberation
from the Debian packages. The image is [`benchmarks/Dockerfile`](benchmarks/Dockerfile).

| Tool | Version | How it ran |
|---|---|---|
| pdfgen | this repo | `pdfgen -q in.html out.pdf` |
| WeasyPrint | 70.0 (Python 3.13) | `weasyprint in.html out.pdf` |
| Chromium | headless shell via Playwright 1.66 | [`chromium.js`](benchmarks/chromium.js): one browser launch per PDF, `page.pdf()` |
| go-pdfkit/html2pdf | v0.4.1 (pure Go) | a 20-line program calling `html2pdf.Export` (in the Dockerfile) |

## Results

Wall time in seconds / CPU time in seconds / peak RSS in MiB / PDF size in KiB.

| Document | pdfgen | WeasyPrint | Chromium | go-pdfkit |
|---|---|---|---|---|
| Long text (48 pages) | **0.41** / 0.55 / **61** / **172** | 1.74 / 1.72 / 83 / 186 | 0.88 / 0.53 / 118 / 320 (39) | 0.07 / 0.09 / 67 / 222 |
| Large table (18 pages) | **0.17** / 0.24 / **61** / 142 | 1.92 / 1.92 / 129 / 144 | 0.87 / 0.53 / 117 / 132 (17) | 0.10 / 0.12 / 94 / 158 (23) |
| Counters and notes (46 pages) | **0.15** / 0.20 / **48** / **98** | 1.22 / 1.21 / 87 / 103 | 0.91 / 0.52 / 117 / 177 (40) | 0.08 / 0.10 / 90 / 129 (50) |
| Inline SVG (3 pages) | **0.08** / 0.15 / **55** / 606 | 0.79 / 0.79 / 98 / 584 | 0.83 / 0.54 / 119 / 608 (2) | 26.3 / 33.0 / 95 / 943 |
| Flex and grid (9 pages) | **0.32** / 0.40 / **51** / **74** | 5.31 / 5.28 / 81 / 79 | 0.87 / 0.52 / 118 / 236 (17) | 0.06 / 0.07 / 62 / 103 (31) |
| Many images (4 pages) | **0.04** / 0.07 / **34** / 99 | 0.54 / 0.53 / 69 / 99 | 0.85 / 0.53 / 117 / 147 (3) | 0.03 / 0.03 / 51 / 11 (2) |

A page count in parentheses is shown where it differs from the first column.

## Reading the numbers

- **pdfgen vs WeasyPrint:** the same page counts on every document, 4 to 17
  times faster with 27 to 53% less memory and about the same file size.
- **Chromium** is a different engine: it paginates differently (17 pages for
  the flex and grid document instead of 9) and starts a browser per PDF, which
  costs about 0.8 s here whatever the document. A warm browser serving many
  PDFs is faster than this, but it keeps hundreds of MiB resident.
- **go-pdfkit** is the fastest on text and layout because it does less. On the
  long-text document it uses three bundled fonts (no system font lookup), sets
  the text ragged-right where the document asks for `text-align: justify` and
  `hyphens: auto` and drops the first-line indent. It also implements a small
  part of CSS: `@page` features, counters and flex/grid layouts paginate
  differently (31 pages instead of 9), the images document has no images
  (11 KiB), and it took 26 seconds on the SVG document. Compare its numbers
  with that in mind.
- wkhtmltopdf is not in the table: it is archived. Prince and UniPDF are
  commercial.
- Wall time can be lower than CPU time because pdfgen uses several threads.
  Chromium's RSS is that of the `node` process and its largest child.

One document per feature shows one thing; your documents and machine will
differ. Measure with them.

## Reproduce

```sh
docker build -f docs/benchmarks/Dockerfile -t pdfgen-bench .
docker run --rm pdfgen-bench
```

Outside Docker, [`benchmarks/run.py`](benchmarks/run.py) takes `name=command`
pairs, with `{in}` and `{out}` for the files:

```sh
pip install weasyprint
npm i playwright && npx playwright install chromium
python3 docs/benchmarks/run.py \
  'pdfgen=pdfgen -q {in} {out}' \
  'WeasyPrint=weasyprint {in} {out}' \
  'Chromium=node docs/benchmarks/chromium.js {in} {out}'
```

Without cgo (`CGO_ENABLED=0`, the Go shaper, `pdfgen-nocgo` in the image), on
the same machine: text-heavy documents are 5 to 17% slower (long text 0.41 to
0.48 s, counters and notes 0.15 to 0.16 s); the rest is within noise. Memory
and PDF size are the same. A cgo build against glibc instead of the static musl
binary runs at the same speed with 3 to 9 MiB more memory.
