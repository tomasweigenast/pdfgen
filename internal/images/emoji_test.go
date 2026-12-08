package images

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestDrawEmojisEmbedsTheGlyphPNGOnce(t *testing.T) {
	glyph := rgbaPNG(t, gradient3x2())
	emoji := stream.Emoji{ID: "glyph1", PNG: glyph, Width: 3, Height: 2, A: 1, D: 1}
	images := func(emojis ...stream.Emoji) int {
		pdf := renderPDF(t, 40, 20, func(s *stream.Stream) { DrawEmojis(s, 16, 0, 10, 8, "auto", emojis) })
		return bytes.Count(pdf, []byte("/Subtype /Image"))
	}
	once := images(emoji)
	if once == 0 {
		t.Fatal("no image in the PDF")
	}
	if n := images(emoji, emoji, stream.Emoji{ID: "empty", A: 1, D: 1}); n != once {
		t.Fatalf("%d images for the glyph drawn twice, want %d", n, once)
	}
}

func TestDrawEmojisReportsSVGGlyphsItCannotDraw(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	renderPDF(t, 40, 20, func(s *stream.Stream) {
		DrawEmojis(s, 16, 0, 10, 8, "auto", []stream.Emoji{{ID: "svg1", SVG: []byte("<svg/>"), A: 1, D: 1, LineTop: true}})
	})
	if got := strings.Join(logs.Messages(), "\n"); !strings.Contains(got, "Failed to load the SVG glyph svg1") {
		t.Fatalf("logs:\n%s", got)
	}
}

// A color glyph whose PNG cannot be decoded is left out with an error
// message: the rest of the document is still written.
func TestDrawEmojisSkipsBrokenGlyphs(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	for name, png := range map[string][]byte{
		"corrupt": []byte("\x89PNG\r\n\x1a\nnot a png"),
		"huge":    tinyHeaders(t)["png"],
	} {
		emoji := stream.Emoji{ID: name, PNG: png, Width: 3, Height: 2, A: 1, D: 1}
		renderPDF(t, 40, 20, func(s *stream.Stream) {
			DrawEmojis(s, 16, 0, 10, 8, "auto", []stream.Emoji{emoji})
		})
		if got := strings.Join(logs.Messages(), "\n"); !strings.Contains(got, name) {
			t.Errorf("%s: no message, logs:\n%s", name, got)
		}
	}
}
