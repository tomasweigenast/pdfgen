# Running pdfgen in a server

pdfgen renders in-process, so a server is a loop around `Render` and
`WritePDF`. This page says what the goroutines of a server may share, how to
bound memory, time and concurrency from the caller's side, and how to set the
fetcher.

## What to share

Safe to share between goroutines:

- `*HTML`: rendering does not modify it. Render one parsed document from many
  goroutines, each with its own `Options`.
- `*Document`: several goroutines may call `WritePDF` on it. Every file is
  byte-identical to one written alone (apart from timestamps taken from the
  clock, as in PDF/X files without explicit dates). The writes take turns while pages,
  fonts and images are drawn and embedded, then compress in parallel.
- `*Cache` (`NewCache`, `NewDiskCache`): fully concurrent. It keeps every
  image until it is closed, so its memory (or disk) grows with the distinct
  images loaded. Entries are keyed by the fetcher policy, so tenants with
  different fetchers do not see each other's images. A disk cache is read
  again when a document is written: call `Close` only after every render and
  write that uses it has finished.
- `*FontConfiguration`: concurrent use is safe, but the renders and writes
  that share one take turns on its lock.
- `*DefaultFetcher`: safe once configured. Set its fields before the first
  `Fetch` (later changes are ignored) and do not copy it after use. Keep one
  per tenant policy.
- `SetLogger` and the other package-level setters may change while renders
  run.

Not safe to share: a `*CounterStyle` must not be used by two renders at the
same time. Use one per render or per worker.

An `Options` without `FontConfig`, `Cache` or `CounterStyle` gets fresh ones
for each render. That is safe, but each render then pays for loading fonts.

## Bound concurrency and memory

pdfgen does not limit how many renders run at once, and a render of a large
document uses hundreds of megabytes. The caller owns the limit:

- Run a bounded pool of workers (a buffered channel or
  `golang.org/x/sync/semaphore`), about one per CPU.
- A single shared `FontConfiguration` keeps memory low (about 250 MiB for 16
  concurrent renders in our load test), but the renders take turns on its
  lock, so throughput stops growing with the number of workers (about 20 PDFs
  per second in that test). For throughput give each worker a
  `FontConfiguration` of its own and budget for it: about 700 MiB resident at
  16 workers and 1.1 to 1.5 GiB at 64, each with its own config and cache.
  These are figures of one test; measure with your documents.
- Set `GOMEMLIMIT` for the process, and a container memory limit above it, so
  that the collector works harder before the process is killed.
- Reject or truncate input by size before parsing it.

## Time

Pass a `context.Context` to `RenderContext`, `WritePDFContext` and
`WriteFileContext`, and a deadline to every request:

```go
ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
defer cancel()
doc, err := html.RenderContext(ctx, opts)
```

Resources are fetched with the context. Layout and writing stop between
pages, so one very large page or a long style computation is not interrupted
before it finishes: the deadline is a bound on when the next page starts, not
a hard stop. For a hard bound, run renders in a process you can kill, or
watch the deadline from outside.

## Fetcher

For documents you do not control:

```go
fetcher := &pdfgen.DefaultFetcher{
	Timeout:          10 * time.Second,        // connect, headers and each wait for body
	AllowedProtocols: []string{"https", "data"},
	AllowRedirects:   true,
}
html, err := pdfgen.HTMLFromString(src, pdfgen.WithFetcher(fetcher))
```

- The zero value of `DefaultFetcher` refuses private, loopback and link-local
  addresses and redirects, and has no timeout. `NewDefaultFetcher` sets a
  10 second timeout and follows redirects. `Timeout` is a socket-style
  timeout: a server that sends a byte now and then keeps the fetch alive, so
  rely on the context deadline for the total time.
- Private networks stay refused unless `AllowPrivateNetworks` is set. While
  they are refused, `HTTP_PROXY` and `HTTPS_PROXY` are not used.
- Only a document whose base URL is a local `file:` URL can load `file:`
  URLs, with any fetcher. Do not give untrusted HTML a local base
  (`WithBaseURL`) and keep it that way. Naming `file` in `AllowedProtocols`
  of a `DefaultFetcher` lets every document load them.
- Request headers in `Header` are dropped when a redirect leaves the origin,
  and a redirect from https to http is refused.
- Fetches are bounded per rendering: 10000 requests and 4 GiB in total
  (`data:` URLs are not counted, and a redirect is part of its request). The
  default fetcher limits a body to 256 MiB; a fetcher of your own must bound
  its bodies.
- A render can run with a fetcher that allows nothing (`AllowedProtocols:
  []string{}`) when the document has no external resources.

See [Untrusted documents](../README.md#untrusted-documents) for the limits on
the document itself.
