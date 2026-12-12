package pdfgen_test

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// concurrencySource uses what drawing and embedding cache in a document:
// raster and SVG images, inline SVG, image and gradient backgrounds, tables,
// shadows, opacity and text in several fonts, over several pages.
const concurrencySource = `
<style>
  @font-face { font-family: test; src: url(testfont.otf) }
  @font-face { font-family: emoji; src: url(testemoji-colr.ttf) }
  @font-face { font-family: sbix; src: url(testemoji-sbix.ttf) }
  @font-face { font-family: cbdt; src: url(testemoji-cbdt.ttf) }
  @page { size: 300px 400px; margin: 20px;
          @bottom-center { content: counter(page) " / " counter(pages) } }
  body { font: 12px serif }
  .sans { font-family: sans-serif; font-weight: bold }
  .mono { font-family: monospace; font-style: italic }
  .test { font-family: test }
  .back { height: 40px; background: url(pattern.png) repeat, linear-gradient(red, blue) }
  .radial { height: 40px; background: radial-gradient(circle, yellow, green); opacity: .5 }
  .shadow { box-shadow: 3px 3px 2px gray; border: 2px dashed navy; border-radius: 6px }
  table { border-collapse: collapse; width: 100% }
  td { border: 1px solid black; padding: 2px; background: url(pattern.gif) }
  img { width: 20px }
</style>
<p>Serif text <span class="sans">sans bold</span> <span class="mono">mono italic</span>
   <span class="test">test font</span> <span style="font-family: emoji">ABC</span>
   <span style="font-family: sbix">EF</span> <span style="font-family: cbdt">FE</span></p>
<p><img src="pattern.png"><img src="blue.jpg"><img src="pattern.gif"><img src="pattern.svg">
   <img src="not-optimized.jpg"><img src="logo_small.png"><img src="mask.svg">
   <img src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='40' height='20'><text y='15' font-family='monospace'>SVG</text></svg>"></p>
<div class="back"></div>
<div class="radial"></div>
<svg width="120" height="60">
  <defs><linearGradient id="g"><stop offset="0" stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient></defs>
  <rect width="60" height="30" fill="url(#g)"/>
  <circle cx="90" cy="30" r="20" fill="green" opacity=".5"/>
  <text x="5" y="50" font-family="sans-serif">svg text</text>
  <image x="60" y="0" width="20" height="20" href="pattern.png"/>
</svg>
<p class="shadow">Shadowed <a href="#end">link</a></p>
<table>ROWS</table>
<p id="end" style="break-before: page" class="sans">End <img src="pattern.png"></p>
`

func concurrencyHTML(t *testing.T) *pdfgen.HTML {
	t.Helper()
	var rows bytes.Buffer
	for i := range 40 {
		fmt.Fprintf(&rows, "<tr><td>%d</td><td class=sans>row</td><td class=test>cell</td><td><img src=blue.jpg></td></tr>", i)
	}
	source := strings.Replace(concurrencySource, "ROWS", rows.String(), 1)
	h, err := pdfgen.HTMLFromString(source, pdfgen.WithBaseURL(testutil.ResourceURL(t, "pattern.png")))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestWritePDFConcurrently(t *testing.T) {
	disk, _ := cacheDisk(t)
	// Two renderings of the same source are written. With a shared cache,
	// they also share their images, and with a shared font configuration,
	// their fonts.
	renderings := map[string]pdfgen.Options{
		"own":    {},
		"memory": {Cache: pdfgen.NewCache()},
		"disk":   {Cache: disk},
		"fonts":  {Cache: pdfgen.NewCache(), FontConfig: pdfgen.NewFontConfiguration()},
	}
	for name, rendering := range renderings {
		t.Run(name, func(t *testing.T) {
			docs := make([]*pdfgen.Document, 2)
			for i := range docs {
				doc, err := concurrencyHTML(t).Render(rendering)
				if err != nil {
					t.Fatal(err)
				}
				if len(doc.Pages) < 3 {
					t.Fatalf("%d pages, want several", len(doc.Pages))
				}
				docs[i] = doc
			}
			options := []pdfgen.Options{
				{},
				{UncompressedPDF: true},
				{Zoom: 2, FullFonts: true},
				{Hinting: true, PDFVersion: "1.4"},
				{PDFTags: true},
				{PDFVariant: "pdf/a-3a"},
				{PDFVariant: "pdf/ua-2", UncompressedPDF: true},
				{PDFVariant: "debug"},
			}
			// Each PDF written alone, from a fresh rendering of the source,
			// is what every concurrent write gives.
			want := make([][]byte, len(options))
			for i, opts := range options {
				fresh, err := concurrencyHTML(t).Render(pdfgen.Options{Cache: rendering.Cache})
				if err != nil {
					t.Fatal(err)
				}
				var out bytes.Buffer
				if err := fresh.WritePDF(&out, opts); err != nil {
					t.Fatal(err)
				}
				want[i] = out.Bytes()
			}
			var wg sync.WaitGroup
			for i := range 4 * len(options) {
				wg.Add(1)
				go func() {
					defer wg.Done()
					opts := options[i%len(options)]
					var out bytes.Buffer
					if err := docs[i/len(options)%len(docs)].WritePDF(&out, opts); err != nil {
						t.Error(err)
						return
					}
					if !bytes.Equal(out.Bytes(), want[i%len(options)]) {
						t.Errorf("write %d with options %+v gives another PDF", i, opts)
					}
				}()
			}
			wg.Wait()
		})
	}
}

func TestWritePDFTwiceGivesTheSameFile(t *testing.T) {
	// Drawing ellipsized text and boxes split across lines changes state
	// kept in their boxes.
	h, err := pdfgen.HTMLFromString(`
		<style>
		  @page { size: 200px 300px }
		  body { font: 12px serif; width: 120px }
		  .end { overflow: hidden; white-space: nowrap; text-overflow: ellipsis }
		  .clamp { line-clamp: 2; hyphens: auto }
		  span { border: 2px solid red; padding: 0 3px; background: yellow }
		  thead td { overflow: hidden; white-space: nowrap; text-overflow: ellipsis }
		</style>
		<p class="end">An ellipsized line of text that does not fit</p>
		<p class="clamp" lang="en">A clamped paragraph whose lines go on and on, much longer than two lines of the box</p>
		<p><span>a decorated inline box that is split across lines</span></p>
		<table><thead><tr><td class="clamp">A repeated header that is too long for its cell</td></tr></thead>
		  <tbody>` + strings.Repeat("<tr><td>row</td></tr>", 60) + `</tbody></table>`)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var first, second bytes.Buffer
	if err := doc.WritePDF(&first, pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := doc.WritePDF(&second, pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Error("the second PDF differs from the first")
	}
}

func TestWriteCombinedDocumentsConcurrently(t *testing.T) {
	// The pages of a combined document come from renderings with their own
	// font configurations, which the documents they come from are written
	// with at the same time.
	render := func() (first, second, combined *pdfgen.Document) {
		t.Helper()
		var docs [2]*pdfgen.Document
		for i := range docs {
			doc, err := concurrencyHTML(t).Render(pdfgen.Options{FontConfig: pdfgen.NewFontConfiguration()})
			if err != nil {
				t.Fatal(err)
			}
			docs[i] = doc
		}
		pages := append(append([]*pdfgen.Page{}, docs[1].Pages...), docs[0].Pages[0], docs[1].Pages[0])
		return docs[0], docs[1], docs[0].Copy(pages)
	}
	write := func(doc *pdfgen.Document) ([]byte, error) {
		var out bytes.Buffer
		err := doc.WritePDF(&out, pdfgen.Options{})
		return out.Bytes(), err
	}
	// Each PDF written alone, from fresh renderings.
	var want [3][]byte
	first, second, combined := render()
	for i, doc := range []*pdfgen.Document{first, second, combined} {
		out, err := write(doc)
		if err != nil {
			t.Fatal(err)
		}
		want[i] = out
	}
	first, second, combined = render()
	docs := []*pdfgen.Document{first, second, combined}
	var wg sync.WaitGroup
	for i := range 4 * len(docs) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := write(docs[i%len(docs)])
			if err != nil {
				t.Error(err)
				return
			}
			if !bytes.Equal(out, want[i%len(docs)]) {
				t.Errorf("write %d of document %d gives another PDF", i, i%len(docs))
			}
		}()
	}
	wg.Wait()
}
