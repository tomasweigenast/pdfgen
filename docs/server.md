# Running pdfgen in a server

pdfgen renders in-process, so a server is a loop around `Render` and
`WritePDF`. The caller owns concurrency, memory and time limits.

## What to share

Safe between goroutines:

- `*HTML`: render it from many goroutines, each with its own `Options`.
- `*Document`: several goroutines may call `WritePDF`; every file is
  byte-identical to one written alone. Writes take turns while pages, fonts and
  images are embedded, then compress in parallel.
- `*Cache` (`NewCache`, `NewDiskCache`): fully concurrent. It keeps every
  image until closed, so size it to your image set. Close it only after all
  renders and writes that use it have finished.
- `*FontConfiguration`: safe, but renders sharing one take turns on its lock.
- `*DefaultFetcher`: safe once configured. Set its fields before the first
  fetch and do not copy it. Keep one per tenant policy.

Not safe: a `*CounterStyle` in two renders at once. Use one per render.

Without `FontConfig`, `Cache` or `CounterStyle` in `Options`, each render gets
fresh ones and pays to load fonts.

## Limit concurrency and memory

Use a bounded pool, about one worker per CPU:

```go
var sem = make(chan struct{}, runtime.NumCPU())

func handler(w http.ResponseWriter, r *http.Request) {
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-r.Context().Done():
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	src := http.MaxBytesReader(w, r.Body, 5<<20) // bound the input
	html, err := pdfgen.HTMLFromReader(src, pdfgen.WithFetcher(fetcher))
	if err != nil {
		http.Error(w, "bad input", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	if err := html.WritePDFContext(ctx, w, pdfgen.Options{FontConfig: fonts}); err != nil {
		log.Print(err)
	}
}
```

- **One shared `FontConfiguration`** keeps memory low (about 250 MiB for 16
  concurrent renders) but throughput flattens at about 20 PDFs/s because
  renders take turns on it.
- **One per worker** scales better but costs about 700 MiB at 16 workers and
  1.1 to 1.5 GiB at 64. These figures are from one test: measure yours.
- Set `GOMEMLIMIT` and a container limit above it.

## Time

Pass a `context.Context` to `RenderContext`, `WritePDFContext` and
`WriteFileContext`. Resources are fetched with it, and layout and writing stop
between pages. One very large page is not interrupted mid-way, so the deadline
bounds when the next page starts, not a hard stop. For a hard bound, render in
a process you can kill.

## Fetcher

For documents you do not control:

```go
fetcher := &pdfgen.DefaultFetcher{
	Timeout:          10 * time.Second, // per socket wait; use the context for total time
	AllowedProtocols: []string{"https", "data"},
	AllowRedirects:   true,
}
```

- The zero value refuses private addresses and redirects and has no timeout;
  `NewDefaultFetcher` sets 10 seconds and follows redirects.
- Naming `file` in `AllowedProtocols` lets every document load local files.
- A render that needs no external resources can use
  `AllowedProtocols: []string{}`.
- A fetcher of your own must bound its response bodies.

Limits and the threat model: [SECURITY.md](../SECURITY.md).
