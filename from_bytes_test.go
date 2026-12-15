package pdfgen_test

import (
	"bytes"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// HTMLFromBytes and CSSFromBytes decode their bytes as the other sources do.
func TestFromBytesDecodesLikeTheOtherSources(t *testing.T) {
	const style = "@page { size: 60px 30px; margin: 0 }"
	latin1 := []byte("<meta charset=iso-8859-1><style>" + style + "</style><p>caf\xe9")
	fromBytes, err := pdfgen.HTMLFromBytes(latin1)
	if err != nil {
		t.Fatal(err)
	}
	fromString, err := pdfgen.HTMLFromString("<meta charset=utf-8><style>" + style + "</style><p>café")
	if err != nil {
		t.Fatal(err)
	}
	opts := pdfgen.Options{UncompressedPDF: true, PDFIdentifier: []byte("id")}
	if !bytes.Equal(render(t, fromBytes, opts), render(t, fromString, opts)) {
		t.Error("HTMLFromBytes did not decode the latin-1 document like the same text in a string")
	}

	h, err := pdfgen.HTMLFromString(`<p>a`)
	if err != nil {
		t.Fatal(err)
	}
	css := pdfgen.CSSFromBytes([]byte("@charset \"iso-8859-1\"; " + style + " p::after { content: \"\xe9\" }"))
	want := pdfgen.CSSFromString(style + ` p::after { content: "é" }`)
	got := render(t, h, pdfgen.Options{UncompressedPDF: true, PDFIdentifier: []byte("id"), Stylesheets: []*pdfgen.CSS{css}})
	if !bytes.Equal(got, render(t, h, pdfgen.Options{UncompressedPDF: true, PDFIdentifier: []byte("id"), Stylesheets: []*pdfgen.CSS{want}})) {
		t.Error("CSSFromBytes did not decode the latin-1 stylesheet like the same text in a string")
	}
	if !bytes.Contains(got, []byte("/MediaBox [0 0 45 22.5]")) {
		t.Error("the stylesheet was not applied")
	}
}
