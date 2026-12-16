package pdfgen_test

import (
	"bytes"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// The rendering ignores the fields of the writing and the writing those of
// the rendering, even when their values are invalid.
func TestOptionsOfTheOtherPhaseAreIgnored(t *testing.T) {
	h := fromString(t, `<style>p { color: red }</style><p>a`)
	write := pdfgen.Options{UncompressedPDF: true, PDFIdentifier: []byte("id")}
	want := render(t, h, write)

	// Fields of the writing only, invalid ones included.
	writeOnly := pdfgen.Options{
		Attachments: []*pdfgen.Attachment{nil}, PDFVersion: "bad", Zoom: -1,
		UncompressedPDF: true, PDFTags: true, OutputIntent: "none", FullFonts: true,
	}
	doc, err := h.Render(writeOnly)
	if err != nil {
		t.Fatalf("Render with the fields of the writing: %v", err)
	}
	var got bytes.Buffer
	if err := doc.WritePDF(&got, write); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Error("the fields of the writing changed the rendering")
	}

	// Fields of the rendering only, invalid ones included.
	renderOnly := write
	renderOnly.Stylesheets = []*pdfgen.CSS{nil, pdfgen.CSSFromString("p { color: blue }")}
	renderOnly.DPI = -1
	renderOnly.JPEGQuality = 5
	renderOnly.Shaper = "bogus"
	renderOnly.PresentationalHints = true
	got.Reset()
	if err := doc.WritePDF(&got, renderOnly); err != nil {
		t.Fatalf("WritePDF with the fields of the rendering: %v", err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Error("the fields of the rendering changed the writing")
	}
}
