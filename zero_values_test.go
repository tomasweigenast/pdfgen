package pdfgen_test

import (
	"io"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// The zero values of the exported types, and nil ones, are not made by the
// package: using them is an error, not a panic.
func TestZeroValuesAreErrorsNotPanics(t *testing.T) {
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]func() error{
		"write a zero document":   func() error { return (&pdfgen.Document{}).WritePDF(io.Discard, pdfgen.Options{}) },
		"write a nil document":    func() error { var d *pdfgen.Document; return d.WritePDF(io.Discard, pdfgen.Options{}) },
		"write a zero file":       func() error { return (&pdfgen.Document{}).WriteFile(t.TempDir()+"/x.pdf", pdfgen.Options{}) },
		"render a zero HTML":      func() error { _, err := (&pdfgen.HTML{}).Render(pdfgen.Options{}); return err },
		"write to a nil writer":   func() error { return h.WritePDF(nil, pdfgen.Options{}) },
		"zero font configuration": func() error { return h.WritePDF(io.Discard, pdfgen.Options{FontConfig: &pdfgen.FontConfiguration{}}) },
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			if err := run(); err == nil {
				t.Error("no error")
			}
		})
	}
	if tree := (&pdfgen.Document{}).Outline(pdfgen.OutlineOptions{}); tree != nil {
		t.Errorf("bookmarks of a zero document: %v", tree)
	}
	var nilDoc *pdfgen.Document
	if tree := nilDoc.Outline(pdfgen.OutlineOptions{}); tree != nil {
		t.Errorf("bookmarks of a nil document: %v", tree)
	}
}

// A zero Document can combine pages of other documents.
func TestCopyOfZeroDocumentWritesPages(t *testing.T) {
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var zero pdfgen.Document
	combined := zero.Copy(doc.Pages)
	if len(combined.Pages) != len(doc.Pages) {
		t.Fatalf("%d pages, want %d", len(combined.Pages), len(doc.Pages))
	}
	if err := combined.WritePDF(io.Discard, pdfgen.Options{}); err != nil {
		t.Errorf("writing the copy of a zero document: %v", err)
	}
	var nilDoc *pdfgen.Document
	if got := nilDoc.Copy(doc.Pages); len(got.Pages) != len(doc.Pages) {
		t.Errorf("copy by a nil document has %d pages", len(got.Pages))
	}
}

func TestCopyOfNilDocument(t *testing.T) {
	var d *pdfgen.Document
	if got := d.Copy(nil); got == nil {
		t.Fatal("Copy(nil) on a nil Document returned nil")
	}
	if got := d.Copy([]*pdfgen.Page{nil}); got == nil || len(got.Pages) != 0 {
		t.Fatalf("Copy of nil pages = %+v", got)
	}
}
