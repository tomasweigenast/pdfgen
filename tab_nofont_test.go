package pdfgen_test

import (
	"io"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// A tab in preformatted text, in a document where no font has any of the
// characters (a machine without fonts), moves the text but has no font to
// show: drawing it used to dereference the missing face.
func TestTabWithoutAnyFontIsOnlyAMove(t *testing.T) {
	fonts := pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())
	for _, src := range []string{
		"<pre>\ta</pre>",
		"<pre>a\tb\t\tc</pre>",
		"<pre>\t  spaced\n\ntext </pre>",
		`<style>@page{@top-left{content:"\9 x"}}</style><pre>\t</pre>`,
	} {
		h, err := pdfgen.HTMLFromString(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.WritePDF(io.Discard, pdfgen.Options{FontConfig: fonts}); err != nil {
			t.Errorf("%q: %v", src, err)
		}
	}
}
