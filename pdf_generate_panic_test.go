package pdfgen_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
)

// panicHandler is a log handler that panics, standing in for a failure while
// the file is assembled.
type panicHandler struct{}

func (panicHandler) Enabled(context.Context, slog.Level) bool  { return true }
func (panicHandler) Handle(context.Context, slog.Record) error { panic("handler failed") }
func (h panicHandler) WithAttrs([]slog.Attr) slog.Handler      { return h }
func (h panicHandler) WithGroup(string) slog.Handler           { return h }

// A program that recovers from a panic while a document is written, as an
// HTTP server does, must still be able to write the next document: the font
// configurations of the first one cannot stay locked.
func TestWritingAfterARecoveredPanicDoesNotDeadlock(t *testing.T) {
	// Tagged output without a lang attribute logs an error while the file is
	// assembled.
	doc := docRender(t, fakeHTML(t, `<body>text</body>`), pdfgen.Options{})
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic of the logger did not reach the caller")
			}
		}()
		_ = doc.WritePDF(&bytes.Buffer{}, pdfgen.Options{PDFTags: true, Logger: slog.New(panicHandler{})})
	}()

	done := make(chan error, 1)
	go func() {
		done <- doc.WritePDF(&bytes.Buffer{}, pdfgen.Options{PDFTags: true, Logger: slog.New(slog.DiscardHandler)})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("WritePDF: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("writing the document again deadlocked")
	}
}
