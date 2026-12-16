package main

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	opts := options()
	opts.UncompressedPDF = true // to find the entries below
	if err := run(&buf, opts); err != nil {
		t.Fatal(err)
	}
	pdf := buf.Bytes()
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatal("not a PDF file")
	}
	for _, s := range []string{"/OutputIntents", "/StructTreeRoot", "/AFRelationship /Data", "(invoice.json)"} {
		if !bytes.Contains(pdf, []byte(s)) {
			t.Errorf("%q not found", s)
		}
	}
}
