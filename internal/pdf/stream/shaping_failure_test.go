package stream_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

type panickingShaper struct{}

func (panickingShaper) Shape(shape.Run) []shape.Glyph { panic("shaper bug") }

// A run the shaper failed on is warned of once, when it fails, and not again
// for each of its characters when it is drawn.
func TestDrawingAFailedRunWarnsOnce(t *testing.T) {
	c := logging.StartCapture()
	defer c.Close()

	fc := fonts.NewFontConfiguration(fonts.WithoutSystemFonts())
	rule := fonts.FontFaceRule{Family: "testfont", Src: []fonts.Source{{Value: "testfont.otf"}}}
	fetch := func(name string) ([]byte, error) { return os.ReadFile(testutil.ResourcePath(t, name)) }
	if err := fc.AddFontFace(rule, fetch); err != nil {
		t.Fatal(err)
	}
	ctx := linebreak.NewContextShaper(fc, panickingShaper{})
	lay := linebreak.NewLayout(ctx, "abcdef", linebreak.NewStyle(16, "testfont"), nil, 0)
	line := lay.FirstLine()
	renderTextPDF(t, 100, 50, func(s *stream.Stream) {
		s.BeginText()
		s.ShowLine(line, lay.Text)
		s.EndText()
	})
	w := c.Warnings()
	if len(w) != 1 || !strings.Contains(w[0], "shaper bug") {
		t.Errorf("warnings = %q, want exactly the one of the shaper", w)
	}
}

// Glyphs a face lacks still warn for each character.
func TestDrawingMissingGlyphsStillWarns(t *testing.T) {
	c := logging.StartCapture()
	defer c.Close()

	fc := fonts.NewFontConfiguration(fonts.WithoutSystemFonts())
	rule := fonts.FontFaceRule{Family: "testfont", Src: []fonts.Source{{Value: "testfont.otf"}}}
	fetch := func(name string) ([]byte, error) { return os.ReadFile(testutil.ResourcePath(t, name)) }
	if err := fc.AddFontFace(rule, fetch); err != nil {
		t.Fatal(err)
	}
	lay := linebreak.NewLayout(linebreak.NewContextShaper(fc, shape.GoText{}), "中文", linebreak.NewStyle(16, "testfont"), nil, 0)
	line := lay.FirstLine()
	renderTextPDF(t, 100, 50, func(s *stream.Stream) {
		s.BeginText()
		s.ShowLine(line, lay.Text)
		s.EndText()
	})
	n := 0
	for _, w := range c.Warnings() {
		if strings.Contains(w, ".notdef glyph rendered") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d .notdef warnings, want one for each of the 2 characters: %q", n, c.Warnings())
	}
}

// An ellipsis whose shaping failed still maps its glyphs to the ellipsis
// text, not to a character of the paragraph.
func TestFailedEllipsisKeepsItsToUnicodeText(t *testing.T) {
	c := logging.StartCapture()
	defer c.Close()

	fc := fonts.NewFontConfiguration(fonts.WithoutSystemFonts())
	rule := fonts.FontFaceRule{Family: "testfont", Src: []fonts.Source{{Value: "testfont.otf"}}}
	fetch := func(name string) ([]byte, error) { return os.ReadFile(testutil.ResourcePath(t, name)) }
	if err := fc.AddFontFace(rule, fetch); err != nil {
		t.Fatal(err)
	}
	ctx := linebreak.NewContextShaper(fc, panickingShaper{})
	lay := linebreak.NewLayout(ctx, "abc", linebreak.NewStyle(16, "testfont"), nil, 0)
	run := *lay.FirstLine().Runs[0]
	run.Ellipsis = "…"
	pdf := renderTextPDF(t, 100, 50, func(s *stream.Stream) {
		s.BeginText()
		s.ShowRun(&run, lay.Text, new(float64))
		s.EndText()
	})
	if !bytes.Contains(pdf, []byte("2026")) {
		t.Error("the ToUnicode map has no U+2026 for the failed ellipsis")
	}
	if bytes.Contains(pdf, []byte("<0061>")) && !bytes.Contains(pdf, []byte("2026")) {
		t.Error("the ellipsis was mapped to a character of the paragraph")
	}
}
