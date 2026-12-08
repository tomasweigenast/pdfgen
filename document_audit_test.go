package pdfgen_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

// recordingHandler keeps the messages it receives.
type recordingHandler struct {
	mu   sync.Mutex
	msgs []string
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *recordingHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.msgs = append(h.msgs, r.Message)
	return nil
}
func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordingHandler) WithGroup(string) slog.Handler      { return h }
func (h *recordingHandler) messages() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.msgs...)
}

func TestCopyKeepsRenderingLogger(t *testing.T) {
	rec := &recordingHandler{}
	logger := slog.New(rec)
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	// The attachment cannot be read, which the writing reports.
	bad := pdfgen.AttachmentFromURL("file:///nonexistent/attachment.bin")
	opts := pdfgen.Options{Attachments: []*pdfgen.Attachment{bad}}

	before := len(rec.messages())
	if err := doc.WritePDF(io.Discard, opts); err != nil {
		t.Fatal(err)
	}
	direct := len(rec.messages()) - before
	if direct == 0 {
		t.Fatal("the document did not report the failed attachment to its logger")
	}
	if err := doc.Copy(nil).WritePDF(io.Discard, opts); err != nil {
		t.Fatal(err)
	}
	if got := len(rec.messages()) - before - direct; got != direct {
		t.Errorf("a copy of the document reported %d messages to the logger of its rendering, want %d", got, direct)
	}
}

func TestFinisherFailureWritesNothing(t *testing.T) {
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	var out bytes.Buffer
	err = doc.WritePDF(&out, pdfgen.Options{Finisher: func(*pdfgen.Document, *pdfwriter.PDF) error { return boom }})
	if !errors.Is(err, boom) {
		t.Fatalf("error %v, want %v", err, boom)
	}
	if out.Len() != 0 {
		t.Errorf("%d bytes written although the finisher failed", out.Len())
	}
}

// A finisher that panics must not leave the document, or its fonts, locked
// for the writes that follow.
func TestFinisherPanicDoesNotLockDocument(t *testing.T) {
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() { _ = recover() }()
		_ = doc.WritePDF(io.Discard, pdfgen.Options{Finisher: func(*pdfgen.Document, *pdfwriter.PDF) error {
			panic("finisher")
		}})
	}()
	done := make(chan error, 1)
	go func() { done <- doc.WritePDF(io.Discard, pdfgen.Options{}) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("writing after a panicking finisher blocks: the document stays locked")
	}
}
