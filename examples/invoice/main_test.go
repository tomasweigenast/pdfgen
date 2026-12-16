package main

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf, sampleInvoice()); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatal("not a PDF file")
	}
}

func TestTableSpansPages(t *testing.T) {
	doc, err := render(sampleInvoice())
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Pages) < 2 {
		t.Fatalf("got %d page, want the table to span several", len(doc.Pages))
	}
}
