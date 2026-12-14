package draw_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/draw"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// Drawing lays the text out again on a copy of the layout of each box, which
// keeps the layout it was given: the pages are kept until the document is
// written, and the lines of every box would hold the shaped text of the
// whole document.
func TestDrawingKeepsTheLayoutsOfTextBoxesReleased(t *testing.T) {
	pages := boxtest.FakeHTML(t, `
		<style>@page { size: 200px } p { font: 10px testfont; margin: 0 }</style>
		<p>ab cd <b>ef</b></p><p style="text-align: justify">ab cd ef gh ij kl mn op qr st uv</p>
		<p style="text-overflow: ellipsis; overflow: hidden; white-space: nowrap; width: 30px">abcdefghij</p>`).RenderPages(t)
	draws := func() []byte {
		var out []byte
		for _, page := range pages {
			s := stream.New(stream.NewResources(nil), stream.Options{PageRectangle: [4]float64{0, 0, page.MarginWidth(), page.MarginHeight()}})
			draw.DrawPage(s, page)
			out = append(out, s.Object().Data...)
		}
		return out
	}
	before := map[*boxes.TextBox]linebreak.Layout{}
	for _, page := range pages {
		for box := range boxes.Descendants(page, false) {
			if text, ok := box.(*boxes.TextBox); ok && text.Layout != nil {
				before[text] = *text.Layout
			}
		}
	}
	if len(before) < 5 {
		t.Fatalf("%d text boxes to draw, want 5", len(before))
	}
	first := draws()
	for text, layout := range before {
		if !reflect.DeepEqual(layout, *text.Layout) {
			t.Errorf("drawing %q changed its layout", text.Text)
		}
		if !text.Layout.Released() && text.JustificationSpacing == 0 {
			t.Errorf("the layout of %q is not released", text.Text)
		}
	}
	if again := draws(); !bytes.Equal(first, again) {
		t.Fatal("drawing the pages again draws something else")
	}
}
