package pdfgen_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

// A context that is done before the call stops it at once.
func TestContextDoneBeforeTheCall(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	h := fromString(t, "<p>a")
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		ctx  context.Context
		want error
	}{{canceled, context.Canceled}, {expired, context.DeadlineExceeded}} {
		if _, err := h.RenderContext(tt.ctx, pdfgen.Options{}); !errors.Is(err, tt.want) {
			t.Errorf("RenderContext: %v, want %v", err, tt.want)
		}
		var out bytes.Buffer
		if err := h.WritePDFContext(tt.ctx, &out, pdfgen.Options{}); !errors.Is(err, tt.want) || out.Len() != 0 {
			t.Errorf("HTML.WritePDFContext: %v with %d bytes, want %v", err, out.Len(), tt.want)
		}
		if err := doc.WritePDFContext(tt.ctx, &out, pdfgen.Options{}); !errors.Is(err, tt.want) || out.Len() != 0 {
			t.Errorf("Document.WritePDFContext: %v with %d bytes, want %v", err, out.Len(), tt.want)
		}
		path := filepath.Join(t.TempDir(), "out.pdf")
		if err := doc.WriteFileContext(tt.ctx, path, pdfgen.Options{}); !errors.Is(err, tt.want) {
			t.Errorf("Document.WriteFileContext: %v, want %v", err, tt.want)
		}
		if err := h.WriteFileContext(tt.ctx, path, pdfgen.Options{}); !errors.Is(err, tt.want) {
			t.Errorf("HTML.WriteFileContext: %v, want %v", err, tt.want)
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a file was left at %s: %v", path, err)
		}
		if _, err := pdfgen.HTMLFromURLContext(tt.ctx, "data:text/html,a", withLocal()); !errors.Is(err, tt.want) {
			t.Errorf("HTMLFromURLContext: %v, want %v", err, tt.want)
		}
	}
}

// cancelingFetcher cancels a context when it is asked for a URL, and serves
// a tiny PNG image or text.
type cancelingFetcher struct {
	cancel context.CancelFunc
	png    []byte
	ctxs   []context.Context
}

func (f *cancelingFetcher) Fetch(ctx context.Context, url string, _ http.Header) (*pdfgen.Response, error) {
	f.ctxs = append(f.ctxs, ctx)
	f.cancel()
	mime, body := "text/plain", []byte("attached")
	if strings.HasSuffix(url, ".png") {
		mime, body = "image/png", f.png
	}
	return &pdfgen.Response{URL: url, Status: 200, MIMEType: mime, Body: io.NopCloser(bytes.NewReader(body))}, nil
}

// A rendering canceled while it fetches its resources stops with the error
// of its context, which its fetches receive.
func TestRenderContextCanceledWhileFetching(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &cancelingFetcher{cancel: cancel, png: pngBytes(t)}
	h := fromString(t, `<img src="a.png"><p style="break-before: page">b`,
		pdfgen.WithBaseURL("pdfgen-custom:dir/"), pdfgen.WithFetcher(f))
	doc, err := h.RenderContext(ctx, pdfgen.Options{})
	if !errors.Is(err, context.Canceled) || doc != nil {
		t.Fatalf("RenderContext: %v, want context.Canceled", err)
	}
	if len(f.ctxs) == 0 || f.ctxs[0].Done() == nil {
		t.Errorf("the fetches did not receive the context of the rendering: %v", f.ctxs)
	}
}

// A writing canceled while it fetches an attachment stops before the
// finisher and writes nothing.
func TestWritePDFContextCanceledWhileFetching(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	doc, err := fromString(t, "<p>a").Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f := &cancelingFetcher{cancel: cancel}
	finished := false
	opts := pdfgen.Options{
		Attachments: []*pdfgen.Attachment{pdfgen.AttachmentFromURL("pdfgen-custom:a.txt", pdfgen.WithFetcher(f))},
		Finisher: func(*pdfgen.Document, *pdfwriter.PDF) error {
			finished = true
			return nil
		},
	}
	var out bytes.Buffer
	err = doc.WritePDFContext(ctx, &out, opts)
	if !errors.Is(err, context.Canceled) || out.Len() != 0 || finished {
		t.Fatalf("WritePDFContext: %v with %d bytes, finisher called: %v", err, out.Len(), finished)
	}
	if len(f.ctxs) != 1 || f.ctxs[0].Done() == nil {
		t.Errorf("the attachment was not fetched with the context of the writing: %v", f.ctxs)
	}
}
