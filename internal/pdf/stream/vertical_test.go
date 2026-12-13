package stream_test

import (
	"bytes"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	pdffonts "github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// renderTextPDF is renderPDF for pages that show text: the fonts the streams
// use are embedded.
func renderTextPDF(t testing.TB, width, height float64, draw func(s *stream.Stream)) []byte {
	t.Helper()
	scale := testutil.PixelZoom * 0.75
	pdf := writer.New()
	colorSpaces := pdf.Add(writer.NewDict())
	resRef := pdf.Reserve()
	res := stream.NewResources(colorSpaces)
	res.Fonts = pdffonts.NewRegistry(false)
	s := stream.New(res, stream.Options{})
	s.Transform(1, 0, 0, -1, 0, height*scale)
	s.Transform(scale, 0, 0, scale, 0, 0)
	draw(s)
	contents := pdf.Add(s.Object())
	fontDict, err := res.Fonts.Build(pdf, pdffonts.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	res.Font = pdf.Add(fontDict)
	if err := res.Embed(pdf, resRef); err != nil {
		t.Fatal(err)
	}
	pdf.AddPage(writer.NewDict(
		"Type", writer.Name("Page"),
		"MediaBox", writer.Array{writer.Int(0), writer.Int(0), writer.Real(width * scale), writer.Real(height * scale)},
		"Contents", contents,
		"Resources", resRef,
	))
	var out bytes.Buffer
	if err := pdf.Write(&out, writer.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// verticalLine lays out text on one vertical line, at 40 px, with a font of
// testdata/resources.
func verticalLine(t testing.TB, file, text, orientation string) (*linebreak.Line, string) {
	t.Helper()
	fc := fonts.NewFontConfiguration(fonts.WithoutSystemFonts())
	rule := fonts.FontFaceRule{Family: "vertical", Src: []fonts.Source{{Value: file}}}
	fetch := func(name string) ([]byte, error) { return os.ReadFile(testutil.ResourcePath(t, name)) }
	if err := fc.AddFontFace(rule, fetch); err != nil {
		t.Fatal(err)
	}
	style := linebreak.NewStyle(40, "vertical")
	style.WritingMode, style.TextOrientation = "vertical-rl", orientation
	lay := linebreak.NewLayout(linebreak.NewContext(fc), text, style, nil, 0)
	return lay.FirstLine(), lay.Text
}

// renderVerticalLine shows a line laid out by verticalLine from (50, 10) on
// a 100×200 px page.
func renderVerticalLine(t *testing.T, line *linebreak.Line, text string) []byte {
	return renderTextPDF(t, 100, 200, func(s *stream.Stream) {
		s.BeginText()
		s.ShowVerticalLine(line, text, 50, 10)
		s.EndText()
	})
}

func inked(img *image.NRGBA, x, y int) bool {
	c := img.NRGBAAt(x, y)
	return c.R < 128 && c.G < 128 && c.B < 128
}

// box is a rectangle in px, which inside points are expected inked or not.
type box struct {
	name                     string
	left, top, right, bottom float64
}

// checkBoxes checks the pixels inside each box, one pixel away from its
// edges.
func checkBoxes(t *testing.T, img *image.NRGBA, ink bool, boxes ...box) {
	t.Helper()
	for _, b := range boxes {
		for y := int(b.top) + 1; y < int(b.bottom)-1; y++ {
			for x := int(b.left) + 1; x < int(b.right)-1; x++ {
				if inked(img, x, y) != ink {
					t.Errorf("%s: pixel (%d, %d) inked = %v, want %v", b.name, x, y, !ink, ink)
					return
				}
			}
		}
	}
}

// The glyphs of the test fonts are boxes in font units; at 40 px a unit is
// 0.04 px. An upright glyph has its vertical origin, (500, 880) units for
// these, on the pen, which moves down from (50, 10) by the vertical advance.
// A sideways glyph is turned clockwise, its baseline at the left of the
// line by half the ascent less the descent, (880-120)/2 units.
func TestShowVerticalLinePixels(t *testing.T) {
	// あ: (100, -70)-(900, 730). The vertical comma: (700, 580)-(900, 780),
	// where the horizontal one is (100, -100)-(300, 100). A: (250, 0)-(350,
	// 700), 600 units wide, turned into a bar across the line at 90 px.
	hiragana := box{"あ", 34, 16, 66, 48}
	verticalComma := box{"vertical comma", 58, 54, 66, 62}
	horizontalComma := box{"horizontal comma", 34, 82, 42, 89}
	sidewaysA := box{"sideways A", 34.8, 100, 62.8, 104}
	for _, c := range []struct {
		name, font string
		inked      []box
		blank      []box
	}{
		{"TrueType", "vertical/verttt.ttf", []box{hiragana, verticalComma, sidewaysA}, []box{horizontalComma}},
		// VORG puts the origin of the vertical comma 50 units higher.
		{"CFF with VORG", "vertical/vertcff.otf", []box{hiragana, {"vertical comma", 58, 56, 66, 64}, sidewaysA}, []box{horizontalComma}},
		// A VORG table does not apply to TrueType outlines.
		{"TrueType with VORG", "vertical/vorgtt.ttf", []box{hiragana, verticalComma, sidewaysA}, nil},
		// Without vertical metrics the em box hangs from the ascender and
		// the comma keeps its horizontal form.
		{"no vertical metrics", "vertical/novert.ttf", []box{hiragana, {"horizontal comma", 34, 81, 42, 89}, sidewaysA}, []box{verticalComma}},
	} {
		t.Run(c.name, func(t *testing.T) {
			line, text := verticalLine(t, c.font, "あ、A", "mixed")
			img := testutil.RasterizePDF(t, renderVerticalLine(t, line, text), testutil.PixelZoom)
			checkBoxes(t, img, true, c.inked...)
			checkBoxes(t, img, false, c.blank...)
			checkBoxes(t, img, false,
				box{"left of the line", 0, 0, 33, 200},
				box{"right of the line", 67, 0, 100, 200},
				box{"after the line", 0, 106, 100, 200})
		})
	}
}

// With text-orientation: upright, Latin letters stand upright and advance by
// their vertical advance.
func TestShowVerticalLineUprightLatin(t *testing.T) {
	line, text := verticalLine(t, "vertical/verttt.ttf", "AA", "upright")
	img := testutil.RasterizePDF(t, renderVerticalLine(t, line, text), testutil.PixelZoom)
	// A: (250, 0)-(350, 700), origin (300, 880), vertical advance 800.
	checkBoxes(t, img, true,
		box{"first A", 48, 17.2, 52, 45.2},
		box{"second A", 48, 49.2, 52, 77.2})
	checkBoxes(t, img, false, box{"between", 40, 46, 60, 48.5})
}

// Rotated glyphs of vrt2 are shown upright, from top to bottom.
func TestShowVerticalLineRotatedGlyphs(t *testing.T) {
	line, text := verticalLine(t, "vertical/vertcff.otf", "AB", "mixed")
	img := testutil.RasterizePDF(t, renderVerticalLine(t, line, text), testutil.PixelZoom)
	// The rotated A is (120, 530)-(820, 630) and B (120, 380)-(220, 780),
	// with origin (500, 880) and advances of 600 units.
	checkBoxes(t, img, true,
		box{"rotated A", 34.8, 20, 62.8, 24},
		box{"rotated B", 34.8, 38, 38.8, 54})
}

// Glyphs without vertical writing in PDF, bitmaps, are placed one by one.
func TestShowVerticalLineBitmapFont(t *testing.T) {
	line, text := verticalLine(t, "testfont.otb", "AAAA", "upright")
	img := testutil.RasterizePDF(t, renderVerticalLine(t, line, text), testutil.PixelZoom)
	ink := 0
	for y := 0; y < 200; y++ {
		for x := 0; x < 100; x++ {
			if inked(img, x, y) {
				ink++
				if x < 20 || x > 80 {
					t.Fatalf("pixel (%d, %d) inked, away from the line", x, y)
				}
			}
		}
	}
	if ink == 0 {
		t.Error("nothing drawn")
	}
}

// Text shown in vertical writing is extracted in reading order.
func TestShowVerticalLineText(t *testing.T) {
	path, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not found in PATH")
	}
	for _, orientation := range []string{"mixed", "upright"} {
		line, text := verticalLine(t, "vertical/verttt.ttf", "あ、。「漢」ーAB", orientation)
		file := filepath.Join(t.TempDir(), "vertical.pdf")
		pdf := renderTextPDF(t, 100, 400, func(s *stream.Stream) {
			s.BeginText()
			s.ShowVerticalLine(line, text, 50, 10)
			s.EndText()
		})
		if err := os.WriteFile(file, pdf, 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
		if err != nil {
			t.Fatalf("pdftotext: %v\n%s", err, out)
		}
		if got := strings.Join(strings.Fields(string(out)), ""); got != "あ、。「漢」ーAB" {
			t.Errorf("%s: extracted text = %q", orientation, got)
		}
	}
}
