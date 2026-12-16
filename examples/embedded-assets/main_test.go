package main

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatal("not a PDF file")
	}
}

// TestAssetsLoad fails when a resource cannot be fetched, which the
// rendering only reports as a warning.
func TestAssetsLoad(t *testing.T) {
	var warnings bytes.Buffer
	pdfgen.SetLogger(slog.New(slog.NewTextHandler(&warnings, &slog.HandlerOptions{Level: slog.LevelWarn})))
	defer pdfgen.SetLogger(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err := run(io.Discard); err != nil {
		t.Fatal(err)
	}
	if warnings.Len() > 0 {
		t.Fatalf("warnings:\n%s", warnings.String())
	}
}
