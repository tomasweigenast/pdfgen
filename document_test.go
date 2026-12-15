package pdfgen_test

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// docRender renders h with the default options.
func docRender(t testing.TB, h *pdfgen.HTML, opts pdfgen.Options) *pdfgen.Document {
	t.Helper()
	d, err := h.Render(opts)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return d
}

// docPDF writes d as an uncompressed PDF file at the zoom that gives one
// image pixel per CSS pixel.
func docPDF(t testing.TB, d *pdfgen.Document) []byte {
	t.Helper()
	var out bytes.Buffer
	opts := pdfgen.Options{Zoom: testutil.PixelZoom, UncompressedPDF: true}
	if err := d.WritePDF(&out, opts); err != nil {
		t.Fatalf("WritePDF: %v", err)
	}
	return out.Bytes()
}

// docPNG writes d as a PNG file at resolution dots per inch.
func docPNG(t testing.TB, d *pdfgen.Document, resolution float64) []byte {
	t.Helper()
	testutil.RequireGhostscript(t)
	return testutil.WritePNG(t, docPDF(t, d), testutil.PixelZoom*96/resolution)
}

func docPNGSize(t testing.TB, data []byte) (width, height int) {
	t.Helper()
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	return cfg.Width, cfg.Height
}

func TestLowLevelAPI(t *testing.T) {
	testutil.AssertNoLogs(t)
	css := pdfgen.CSSFromString(`
		@page { margin: 2px; size: 8px }
		html { background: #00f; }
		body { background: #f00; width: 1px; height: 1px }
	`)
	opts := pdfgen.Options{Stylesheets: []*pdfgen.CSS{css}}

	t.Run("one page", func(t *testing.T) {
		html := fakeHTML(t, "<body>")
		if pdf := writeFakePDF(t, html, opts); !bytes.HasPrefix(pdf, []byte("%PDF")) {
			t.Errorf("PDF file starts with %q", pdf[:4])
		}
		want := writePNG(t, html, opts, 96)

		document := docRender(t, html, opts)
		if len(document.Pages) != 1 {
			t.Fatalf("got %d pages, want 1", len(document.Pages))
		}
		page := document.Pages[0]
		if page.Width != 8 || page.Height != 8 {
			t.Errorf("page is %gx%g, want 8x8", page.Width, page.Height)
		}
		if got := docPNG(t, document, 96); !bytes.Equal(got, want) {
			t.Error("document renders differently from the HTML written directly")
		}
		if got := docPNG(t, document.Copy([]*pdfgen.Page{page}), 96); !bytes.Equal(got, want) {
			t.Error("copy of the page renders differently from the document")
		}
	})

	t.Run("resolution 192", func(t *testing.T) {
		document := docRender(t, fakeHTML(t, "<body>"), opts)
		checkPNGPattern(t, docPNG(t, document, 192), "x2")
	})

	t.Run("resolution that is not a multiple of 96", func(t *testing.T) {
		document := docRender(t, fakeHTML(t, "<body>"), opts)
		if w, h := docPNGSize(t, docPNG(t, document, 145.2)); w != 12 || h != 12 {
			t.Errorf("PNG is %dx%d, want 12x12", w, h)
		}
	})

	t.Run("pages of different sizes", func(t *testing.T) {
		document := docRender(t, fakeHTML(t, `
			<style>
				@page:first { size: 5px 10px } @page { size: 6px 4px }
				p { page-break-before: always }
			</style>
			<p></p>
			<p></p>
		`), pdfgen.Options{})
		if len(document.Pages) != 2 {
			t.Fatalf("got %d pages, want 2", len(document.Pages))
		}
		page1, page2 := document.Pages[0], document.Pages[1]
		if page1.Width != 5 || page1.Height != 10 {
			t.Errorf("page 1 is %gx%g, want 5x10", page1.Width, page1.Height)
		}
		if page2.Width != 6 || page2.Height != 4 {
			t.Errorf("page 2 is %gx%g, want 6x4", page2.Width, page2.Height)
		}

		// The widest width and the sum of the heights.
		result := docPNG(t, document, 96)
		if w, h := docPNGSize(t, result); w != 6 || h != 14 {
			t.Errorf("PNG is %dx%d, want 6x14", w, h)
		}
		if got := docPNG(t, document.Copy([]*pdfgen.Page{page1, page2}), 96); !bytes.Equal(got, result) {
			t.Error("copy of both pages renders differently from the document")
		}
		if w, h := docPNGSize(t, docPNG(t, document.Copy([]*pdfgen.Page{page1}), 96)); w != 5 || h != 10 {
			t.Errorf("first page is %dx%d, want 5x10", w, h)
		}
		if w, h := docPNGSize(t, docPNG(t, document.Copy([]*pdfgen.Page{page2}), 96)); w != 6 || h != 4 {
			t.Errorf("second page is %dx%d, want 6x4", w, h)
		}
	})
}

func TestCopyRepeatsPagesWithRelativeBoxes(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.RequireGhostscript(t)
	document := docRender(t, fakeHTML(t, `<div style="position: relative">a`), pdfgen.Options{})
	pages := append(append([]*pdfgen.Page{}, document.Pages...), document.Pages...)
	images := testutil.RasterizePDFPages(t, docPDF(t, document.Copy(pages)), testutil.PixelZoom)
	if len(images) != 2 {
		t.Fatalf("got %d images, want 2", len(images))
	}
	if !bytes.Equal(images[0].Pix, images[1].Pix) {
		t.Error("the two copies of the page look different")
	}
}

const docThreePages = `
	<title>Three pages</title>
	<style>@page { size: 20px } h1 { margin: 0; font-size: 10px; break-after: page }</style>
	<h1>a</h1><h1>b</h1><h1>c</h1>`

func TestCopyKeepsTheOrderOfTheGivenPages(t *testing.T) {
	document := docRender(t, fakeHTML(t, docThreePages), pdfgen.Options{})
	if len(document.Pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(document.Pages))
	}
	reversed := document.Copy([]*pdfgen.Page{document.Pages[2], document.Pages[0]})
	if len(reversed.Pages) != 2 || reversed.Pages[0] != document.Pages[2] || reversed.Pages[1] != document.Pages[0] {
		t.Fatalf("copy has pages %v", reversed.Pages)
	}
	tree := reversed.Outline(pdfgen.OutlineOptions{Scale: 1})
	if len(tree) != 2 || tree[0].Label != "c" || tree[1].Label != "a" {
		t.Errorf("outline of the copy = %+v, want c then a", tree)
	}
	if all := document.Copy(nil); len(all.Pages) != 3 {
		t.Errorf("copy of nil has %d pages, want all 3", len(all.Pages))
	}
	if len(document.Pages) != 3 {
		t.Errorf("copy changed the original, which has %d pages", len(document.Pages))
	}
}

func TestCopyCombinesPagesOfSeveralDocuments(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.RequireGhostscript(t)
	first := docRender(t, fakeHTML(t, `<title>One</title><style>@page { size: 10px 20px }</style><p>a`), pdfgen.Options{})
	second := docRender(t, fakeHTML(t, `
		<title>Two</title>
		<style>@page { size: 30px 40px } p { break-before: page }</style>
		<p>b</p><p>c</p>`), pdfgen.Options{})
	if len(first.Pages) != 1 || len(second.Pages) != 2 {
		t.Fatalf("got %d and %d pages, want 1 and 2", len(first.Pages), len(second.Pages))
	}

	var all []*pdfgen.Page
	all = append(all, first.Pages...)
	all = append(all, second.Pages...)
	combined := first.Copy(all)
	if len(combined.Pages) != 3 {
		t.Fatalf("combined has %d pages, want 3", len(combined.Pages))
	}
	if combined.Metadata.Title != "One" {
		t.Errorf("combined title = %q, want the one of the receiver", combined.Metadata.Title)
	}

	pdf := docPDF(t, combined)
	if n := parsePDF(t, pdf).PageCount; n != 3 {
		t.Errorf("parser reads %d pages, want 3", n)
	}
	images := testutil.RasterizePDFPages(t, pdf, testutil.PixelZoom)
	if len(images) != 3 {
		t.Fatalf("PDF file has %d pages, want 3", len(images))
	}
	sizes := [][2]int{{10, 20}, {30, 40}, {30, 40}}
	for i, img := range images {
		if b := img.Bounds(); b.Dx() != sizes[i][0] || b.Dy() != sizes[i][1] {
			t.Errorf("page %d is %dx%d, want %dx%d", i+1, b.Dx(), b.Dy(), sizes[i][0], sizes[i][1])
		}
	}
	if !bytes.Contains(pdf, []byte("/Title (One)")) {
		t.Error("PDF file does not have the title of the first document")
	}
	if bytes.Contains(pdf, []byte("Two")) {
		t.Error("PDF file has the title of the second document")
	}
}

func TestCopyOfNoPages(t *testing.T) {
	testutil.AssertNoLogs(t)
	document := docRender(t, fakeHTML(t, docThreePages), pdfgen.Options{})
	empty := document.Copy([]*pdfgen.Page{})
	if len(empty.Pages) != 0 {
		t.Fatalf("copy of an empty slice has %d pages, want none", len(empty.Pages))
	}
	if empty.Metadata.Title != "Three pages" {
		t.Errorf("empty copy has title %q", empty.Metadata.Title)
	}
	if tree := empty.Outline(pdfgen.OutlineOptions{Scale: 1}); len(tree) != 0 {
		t.Errorf("outline of an empty copy = %+v", tree)
	}
	pdf := docPDF(t, empty)
	if n := parsePDF(t, pdf).PageCount; n != 0 {
		t.Errorf("parser reads %d pages, want none", n)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Errorf("PDF file of no pages starts with %q", pdf[:min(len(pdf), 8)])
	}
	if bytes.Contains(pdf, []byte("/Type /Page\n")) {
		t.Error("PDF file of no pages has a page")
	}
}

func TestCopyIgnoresPagesNotOfAnyDocument(t *testing.T) {
	document := docRender(t, fakeHTML(t, docThreePages), pdfgen.Options{})
	copied := document.Copy([]*pdfgen.Page{nil, {Width: 1, Height: 1}, document.Pages[1]})
	if len(copied.Pages) != 1 || copied.Pages[0] != document.Pages[1] {
		t.Errorf("copy has pages %v, want only the second", copied.Pages)
	}
}

func TestPageBleed(t *testing.T) {
	document := docRender(t, fakeHTML(t, `
		<style>@page { size: 20px; bleed-top: 1px; bleed-right: 2px; bleed-bottom: 3px; bleed-left: 4px }</style>
		<p>a</p>`), pdfgen.Options{})
	page := document.Pages[0]
	if want := (pdfgen.Sides{Top: 1, Right: 2, Bottom: 3, Left: 4}); page.Bleed != want {
		t.Errorf("bleed = %+v, want %+v", page.Bleed, want)
	}

	plain := docRender(t, fakeHTML(t, "<p>a</p>"), pdfgen.Options{})
	if got := plain.Pages[0].Bleed; got != (pdfgen.Sides{}) {
		t.Errorf("default bleed = %+v, want none", got)
	}
}
