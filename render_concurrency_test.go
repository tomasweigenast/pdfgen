package pdfgen_test

import (
	"bytes"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// One parsed HTML can be rendered by several goroutines at the same time,
// with different options, and each file is the one of a rendering alone.
func TestRenderOneHTMLConcurrently(t *testing.T) {
	h, err := pdfgen.HTMLFromString(`<style>@page { size: 80px 60px }
		p { color: green } @counter-style c { system: cyclic; symbols: "*" } li { list-style: c }</style>
		<form><input name="a"></form><p>one <a href="#t">two</a><ul><li>x</ul><h1 id="t">T</h1>`)
	if err != nil {
		t.Fatal(err)
	}
	all := []pdfgen.Options{
		{},
		{PDFForms: true},
		{PresentationalHints: true},
		{Stylesheets: []*pdfgen.CSS{pdfgen.CSSFromString("p { color: red }")}},
		{PDFTags: true, PDFVariant: "pdf/ua-1"},
	}
	write := func(o pdfgen.Options) []byte {
		o.UncompressedPDF = true
		o.PDFIdentifier = []byte("id")
		o.FontConfig = pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())
		var out bytes.Buffer
		if err := h.WritePDF(&out, o); err != nil {
			t.Error(err)
		}
		return out.Bytes()
	}
	want := make([][]byte, len(all))
	for i, o := range all {
		want[i] = write(o)
	}
	var wg sync.WaitGroup
	for round := range 3 {
		for i, o := range all {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if got := write(o); !bytes.Equal(got, want[i]) {
					t.Errorf("round %d, options %d: the file differs from the one written alone", round, i)
				}
			}()
		}
	}
	wg.Wait()
}
