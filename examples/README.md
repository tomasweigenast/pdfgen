# Examples

Each folder is a small program that uses pdfgen. Run one from the root of the
repository; it writes its PDF file in the current folder.

| Example | What it shows |
|---|---|
| [invoice](invoice) | an `html/template` filled with data; running header, "Page N of M" footer, a table that repeats its header across pages |
| [archival](archival) | a PDF/A-3b file with tagged content and the invoice data attached as JSON |
| [merge](merge) | several documents with different page sizes combined into one file |
| [embedded-assets](embedded-assets) | stylesheet and images embedded in the binary with `go:embed`, served by a custom `Fetcher` |
| [server](server) | an HTTP service that converts posted HTML, with shared fonts and cache, bounded concurrency, input size and time, and a restricted fetcher |

```sh
go run ./examples/invoice        # writes invoice.pdf
go run ./examples/server         # then:
curl --data-binary @page.html http://localhost:8080/ -o page.pdf
```

`go test ./examples/...` runs every example.
