package pdfgen_test

import (
	"bytes"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

func TestPDFTagsOption(t *testing.T) {
	h := fromString(t, `<html lang=en><article>test`)
	out := writeFakePDF(t, h, pdfgen.Options{PDFTags: true})
	for _, want := range []string{"/StructTreeRoot", "/Art"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
	out = writeFakePDF(t, h, pdfgen.Options{})
	if bytes.Contains(out, []byte("/StructTreeRoot")) {
		t.Error("untagged PDF has a structure tree")
	}
}
