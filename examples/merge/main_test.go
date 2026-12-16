package main

import (
	"bytes"
	"testing"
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

func TestMerge(t *testing.T) {
	book, err := merge(parts)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(book.Pages); got < 4 {
		t.Fatalf("got %d pages, want at least 4", got)
	}
	if p := book.Pages[1]; p.Width <= p.Height {
		t.Errorf("page 2 is %.0fx%.0f, want landscape", p.Width, p.Height)
	}
}
