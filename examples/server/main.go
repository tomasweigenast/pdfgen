// Command server is an HTTP service that turns the HTML posted to it into a
// PDF file:
//
//	go run ./examples/server
//	curl --data-binary @page.html http://localhost:8080/ -o page.pdf
//
// It shares fonts and images between requests, bounds the number of
// concurrent renders, the size of the input and the time of each request,
// and only fetches resources over HTTPS or from data: URLs.
package main

import (
	"context"
	"log"
	"net/http"
	"runtime"
	"time"

	"github.com/tomasweigenast/pdfgen"
)

type converter struct {
	fonts   *pdfgen.FontConfiguration // shared: fonts load once
	cache   *pdfgen.Cache             // shared: images load once
	fetcher *pdfgen.DefaultFetcher    // shared: configured before use
	slots   chan struct{}             // bounds concurrent renders
}

func newConverter() *converter {
	fetcher := pdfgen.NewDefaultFetcher()
	fetcher.AllowedProtocols = []string{"https", "data"} // no file: or http:
	fetcher.Timeout = 10 * time.Second
	// Private networks (localhost, 10.0.0.0/8...) are refused by default.

	return &converter{
		fonts:   pdfgen.NewFontConfiguration(),
		cache:   pdfgen.NewCache(),
		fetcher: fetcher,
		slots:   make(chan struct{}, runtime.NumCPU()),
	}
}

func (c *converter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST the HTML to convert", http.StatusMethodNotAllowed)
		return
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-r.Context().Done():
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	body := http.MaxBytesReader(w, r.Body, 5<<20) // at most 5 MiB of HTML
	html, err := pdfgen.HTMLFromReader(body, pdfgen.WithFetcher(c.fetcher))
	if err != nil {
		http.Error(w, "cannot read the HTML", http.StatusBadRequest)
		return
	}
	opts := pdfgen.Options{FontConfig: c.fonts, Cache: c.cache}
	// Render before writing anything, so that a failure can still be
	// answered with an error status.
	doc, err := html.RenderContext(ctx, opts)
	if err != nil {
		log.Print(err)
		http.Error(w, "cannot render the HTML", http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	if err := doc.WritePDFContext(ctx, w, opts); err != nil {
		log.Print(err) // the response has started: only log
	}
}

func main() {
	c := newConverter()
	defer c.cache.Close()
	srv := &http.Server{
		Addr:              ":8080",
		Handler:           c,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
