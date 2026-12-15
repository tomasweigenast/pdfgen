package urls

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// Limits of what one rendering fetches. Each resource is bounded on its
// own, but a document could otherwise make the renderer send requests to a
// server, or read bytes, without end, one distinct URL at a time. A real
// document fetches a few hundred resources at most, and its images and
// fonts weigh far less than these totals.
var (
	maxDocumentFetches          = 10000
	maxDocumentFetchBytes int64 = 4 << 30
)

// errFetchBudget is returned for the fetches of a rendering past its
// limits.
var errFetchBudget = errors.New("the document fetches too many resources")

// fetchBudget counts the fetches of a rendering.
type fetchBudget struct {
	logger *slog.Logger

	mu      sync.Mutex
	fetches int
	bytes   int64
	warned  bool
}

// over warns once that the limits are reached, and returns errFetchBudget.
// It is called with mu held.
func (b *fetchBudget) over() error {
	if !b.warned {
		b.warned = true
		logging.Warnf(b.logger, "The document fetches too many resources: the others are not loaded")
	}
	return errFetchBudget
}

// WithFetchBudget returns f counting the fetches of one rendering against
// its limits; the resources past them are not fetched, with a warning to
// logger. The restriction of ForSource applied to the result keeps the
// count.
func WithFetchBudget(f Fetcher, logger *slog.Logger) Fetcher {
	if f == nil {
		return nil
	}
	if b, ok := f.(*budgetFetcher); ok {
		f = b.inner
	}
	return &budgetFetcher{inner: f, budget: &fetchBudget{logger: logger}}
}

// budgetFetcher counts the fetches of inner in budget.
type budgetFetcher struct {
	inner  Fetcher
	budget *fetchBudget
}

func (b *budgetFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*Response, error) {
	if strings.EqualFold(Scheme(url), "data") {
		return b.inner.Fetch(ctx, url, headers)
	}
	bg := b.budget
	bg.mu.Lock()
	if bg.fetches >= maxDocumentFetches || bg.bytes >= maxDocumentFetchBytes {
		err := bg.over()
		bg.mu.Unlock()
		return nil, &FetchError{URL: url, Err: err}
	}
	bg.fetches++
	bg.mu.Unlock()
	resp, err := b.inner.Fetch(ctx, url, headers)
	if err != nil {
		return nil, err
	}
	resp.Body = &budgetBody{ReadCloser: resp.Body, budget: bg}
	return resp, nil
}

// budgetBody counts the bytes read from a body.
type budgetBody struct {
	io.ReadCloser
	budget *fetchBudget
}

func (b *budgetBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	bg := b.budget
	bg.mu.Lock()
	defer bg.mu.Unlock()
	bg.bytes += int64(n)
	if bg.bytes > maxDocumentFetchBytes {
		return n, bg.over()
	}
	return n, err
}

// LocalFile implements LocalFile for the body of a local file, which is
// "" and nil for other bodies.
func (b *budgetBody) LocalFile() (string, os.FileInfo) {
	switch body := b.ReadCloser.(type) {
	case LocalFile:
		return body.LocalFile()
	case *os.File:
		if info, err := body.Stat(); err == nil {
			return body.Name(), info
		}
	}
	return "", nil
}
