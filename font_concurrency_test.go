package pdfgen_test

import (
	"bytes"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// Renderings sharing a font configuration and a cache can run at the same
// time as each other and as the writing of documents rendered with them, and
// each file is the one written by a rendering alone.
func TestRenderingsShareAFontConfiguration(t *testing.T) {
	fc := pdfgen.NewFontConfiguration()
	cache := pdfgen.NewCache()
	options := []pdfgen.Options{
		{FontConfig: fc, Cache: cache},
		{FontConfig: fc, Cache: cache, PDFTags: true},
		{FontConfig: fc, Cache: cache, Zoom: 2, FullFonts: true},
	}
	write := func(doc *pdfgen.Document, o pdfgen.Options) []byte {
		var out bytes.Buffer
		if err := doc.WritePDF(&out, o); err != nil {
			t.Error(err)
		}
		return out.Bytes()
	}
	render := func(o pdfgen.Options) *pdfgen.Document {
		doc, err := concurrencyHTML(t).Render(o)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	// Sequential files, from a configuration and a cache of their own.
	want := make([][]byte, len(options))
	for i, o := range options {
		alone := o
		alone.FontConfig, alone.Cache = pdfgen.NewFontConfiguration(), pdfgen.NewCache()
		want[i] = write(render(alone), alone)
	}
	// A document rendered with the shared configuration is written while
	// other renderings use it.
	early := render(options[0])
	var wg sync.WaitGroup
	for round := range 2 {
		for i, o := range options {
			wg.Add(2)
			go func() {
				defer wg.Done()
				if got := write(render(o), o); !bytes.Equal(got, want[i]) {
					t.Errorf("round %d, options %d: the file differs from the one written alone", round, i)
				}
			}()
			go func() {
				defer wg.Done()
				if got := write(early, options[0]); !bytes.Equal(got, want[0]) {
					t.Errorf("round %d: the early document differs from the one written alone", round)
				}
			}()
		}
	}
	wg.Wait()
}
