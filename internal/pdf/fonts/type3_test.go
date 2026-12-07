package fonts_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func drawBitmapText(t testing.TB, full bool) []byte {
	t.Helper()
	face := loadFace(t, testutil.ResourcePath(t, "testfont.otb"))
	return buildPDF(t, 20, 6, fonts.BuildOptions{}, fonts.NewRegistry(full), func(s *stream.Stream) {
		drawText(s, face, 4, 1, 4, "AaA")
	})
}

func TestBitmapFontIsType3(t *testing.T) {
	pdf := drawBitmapText(t, false)
	for _, want := range []string{
		"/Subtype /Type3",
		"/FontBBox [0 0 1 1]",
		"/FontMatrix [1 0 0 1 0 0]",
		"/FirstChar 3",
		"/LastChar 4",
		"/Differences [3 /3 /4]",
		"/Widths [4 4]",
		"/CharProcs",
		"<0003> <0041>",
		"<0004> <0061>",
		" 1 Tf\n[<030403>] TJ",
		"0 0 d0\n2 0 0 3 1 0 cm\nBI\n/IM true\n/W\n2\n/H\n3\n/BPC 1\n/D [1 0]\nID\n\xc0\xc0\xc0\nEI",
		"0 0 d0\n2 0 0 2 1 0 cm\nBI\n/IM true\n/W\n2\n/H\n2\n/BPC 1\n/D [1 0]\nID\n\xc0\xc0\nEI",
	} {
		if !bytes.Contains(pdf, []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}
	for _, unwanted := range []string{"/FontFile", "/FontDescriptor", "/DescendantFonts"} {
		if strings.Contains(string(pdf), unwanted) {
			t.Errorf("output has %q, which a bitmap font does not", unwanted)
		}
	}
	validate(t, pdf)
}

func TestFullBitmapFontHasTheFirstCharacters(t *testing.T) {
	pdf := drawBitmapText(t, true)
	for _, want := range []string{
		"/FirstChar 0",
		"/LastChar 255",
		"/Differences [0 /0 /1 /2 /3 /4]",
		"/Widths [4 4 4 4 4 0 0",
	} {
		if !bytes.Contains(pdf, []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}
	validate(t, pdf)
}

func TestFullAndSubsetBitmapFontsDrawTheSameText(t *testing.T) {
	sub := testutil.RasterizePDF(t, drawBitmapText(t, false), testutil.PixelZoom)
	full := testutil.RasterizePDF(t, drawBitmapText(t, true), testutil.PixelZoom)
	if inkPixels(sub) == 0 {
		t.Fatal("the bitmap text drew nothing")
	}
	if !bytes.Equal(sub.Pix, full.Pix) {
		t.Errorf("subset and full font render differently (%d and %d ink pixels)", inkPixels(sub), inkPixels(full))
	}
}

func TestMissingGlyphsOfBitmapFontsAreBlank(t *testing.T) {
	face := loadFace(t, testutil.ResourcePath(t, "testfont.otb"))
	pdf := buildPDF(t, 8, 6, fonts.BuildOptions{}, fonts.NewRegistry(false), func(s *stream.Stream) {
		font := s.AddFont(face)
		cid := font.MissingCID('☃', 1000)
		font.SetText(cid, "☃")
		s.BeginText()
		s.SetTextMatrix(1, 0, 0, -1, 0, 4)
		s.SetFont(font, 4)
		s.ShowGlyphs([]fonts.TJElement{{CID: cid}})
		s.EndText()
	})
	validate(t, pdf)
	for _, want := range []string{"/FirstChar 5", "/LastChar 5", "/Differences [5 /5]", "/Widths [0]", "[<05>] TJ"} {
		if !bytes.Contains(pdf, []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}
}

func TestBitmapFontAdjustmentsAreInThousandthsOfOneUnit(t *testing.T) {
	face := loadFace(t, testutil.ResourcePath(t, "testfont.otb"))
	pdf := buildPDF(t, 20, 6, fonts.BuildOptions{}, fonts.NewRegistry(false), func(s *stream.Stream) {
		font := s.AddFont(face)
		cid := font.CID(3)
		font.SetText(cid, "A")
		s.BeginText()
		s.SetTextMatrix(1, 0, 0, -1, 0, 4)
		s.SetFont(font, 4)
		s.ShowGlyphs([]fonts.TJElement{{CID: cid, Before: -250, Adjust: -250}, {CID: cid}})
		s.EndText()
	})
	if !bytes.Contains(pdf, []byte(" 1 Tf\n[<>-250<03>-250<03>] TJ")) {
		t.Errorf("unexpected text: %q", pdf)
	}
}

func TestBitmapFontCodesBeyondOneByte(t *testing.T) {
	face := loadFace(t, testutil.ResourcePath(t, "testfont.otb"))
	pdf := buildPDF(t, 8, 6, fonts.BuildOptions{}, fonts.NewRegistry(false), func(s *stream.Stream) {
		font := s.AddFont(face)
		cid := font.MissingCID('☃', 1000)
		font.SetText(cid, "☃")
		s.BeginText()
		s.SetFont(font, 4)
		s.ShowGlyphs([]fonts.TJElement{{CID: 300}, {CID: cid}})
		s.EndText()
	})
	validate(t, pdf)
	// A code that does not fit a byte is shown as code 0.
	for _, want := range []string{"[<0005>] TJ", "/FirstChar 5", "/Differences [5 /5]"} {
		if !bytes.Contains(pdf, []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}
	if bytes.Contains(pdf, []byte("/300")) {
		t.Error("a glyph beyond the 256th has a character procedure")
	}
}
