package fonts_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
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

// bitmapFont returns the test font with its bitmap tables replaced. Every
// glyph gets an index subtable of its own, so that each has its own image
// format; glyphs maps glyph indices to the image format and the data.
func bitmapFont(t testing.TB, glyphs []bitmapTestGlyph) *textfonts.Face {
	t.Helper()
	src, err := os.ReadFile(testutil.ResourcePath(t, "testfont.otb"))
	if err != nil {
		t.Fatal(err)
	}

	ebdt := []byte{0, 2, 0, 0}
	var subtables []byte
	for _, g := range glyphs {
		start := len(ebdt)
		ebdt = append(ebdt, g.data...)
		sub := binary.BigEndian.AppendUint16(nil, 1) // index format 1
		sub = binary.BigEndian.AppendUint16(sub, uint16(g.format))
		sub = binary.BigEndian.AppendUint32(sub, uint32(start))
		sub = binary.BigEndian.AppendUint32(sub, 0)
		sub = binary.BigEndian.AppendUint32(sub, uint32(len(g.data)))
		subtables = append(subtables, sub...)
	}
	n := len(glyphs)
	eblc := []byte{0, 2, 0, 0, 0, 0, 0, 1}
	arrayOffset := 8 + 48
	eblc = binary.BigEndian.AppendUint32(eblc, uint32(arrayOffset))
	eblc = binary.BigEndian.AppendUint32(eblc, uint32(n*8+len(subtables)))
	eblc = binary.BigEndian.AppendUint32(eblc, uint32(n))
	eblc = append(eblc, make([]byte, 48-12)...)
	for i, g := range glyphs {
		eblc = binary.BigEndian.AppendUint16(eblc, uint16(g.gid))
		eblc = binary.BigEndian.AppendUint16(eblc, uint16(g.gid))
		eblc = binary.BigEndian.AppendUint32(eblc, uint32(n*8+i*16))
	}
	eblc = append(eblc, subtables...)

	// Rebuild the font with the new tables.
	count := int(binary.BigEndian.Uint16(src[4:]))
	type table struct {
		tag  string
		data []byte
	}
	var tables []table
	for i := 0; i < count; i++ {
		rec := src[12+i*16:]
		tag := string(rec[:4])
		off, length := binary.BigEndian.Uint32(rec[8:]), binary.BigEndian.Uint32(rec[12:])
		data := src[off : off+length]
		switch tag {
		case "EBLC":
			data = eblc
		case "EBDT":
			data = ebdt
		}
		tables = append(tables, table{tag, data})
	}
	out := append([]byte(nil), src[:12]...)
	offset := 12 + count*16
	var body []byte
	for _, tb := range tables {
		out = append(out, tb.tag...)
		out = binary.BigEndian.AppendUint32(out, 0)
		out = binary.BigEndian.AppendUint32(out, uint32(offset+len(body)))
		out = binary.BigEndian.AppendUint32(out, uint32(len(tb.data)))
		body = append(body, tb.data...)
		body = append(body, make([]byte, (4-len(body)%4)%4)...)
	}
	face, err := textfonts.NewFace(append(out, body...), 0)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

type bitmapTestGlyph struct {
	gid, format int
	data        []byte
}

func TestBitmapImageFormats(t *testing.T) {
	face := bitmapFont(t, []bitmapTestGlyph{
		// Small metrics: height, width, bearings, advance. Byte aligned rows.
		{1, 1, []byte{2, 3, 0, 2, 4, 0xa0, 0x40}},
		// Small metrics, rows packed in bits: 101 010.
		{2, 2, []byte{2, 3, 0, 2, 4, 0xa8}},
		// Big metrics, byte aligned rows.
		{3, 6, []byte{2, 2, 1, 2, 3, 0, 0, 0, 0xc0, 0x80}},
		// Big metrics, rows packed in bits: 11 10.
		{4, 7, []byte{2, 2, 1, 2, 3, 0, 0, 0, 0xe0}},
		// A format that cannot be read draws nothing but takes its place.
		{300, 4, []byte{2, 2, 0, 2, 2, 0xff}},
	})
	for _, full := range []bool{false, true} {
		pdf := buildPDF(t, 20, 6, fonts.BuildOptions{}, fonts.NewRegistry(full), func(s *stream.Stream) {
			font := s.AddFont(face)
			var els []fonts.TJElement
			for _, gid := range []uint16{1, 2, 3, 4} {
				font.SetText(font.CID(gid), "x")
				els = append(els, fonts.TJElement{CID: gid})
			}
			s.BeginText()
			s.SetFont(font, 4)
			s.ShowGlyphs(els)
			s.EndText()
		})
		validate(t, pdf)
		if !bytes.Contains(pdf, []byte("[<01020304>] TJ")) {
			t.Errorf("full=%v: unexpected text", full)
		}
		for i, want := range []string{
			"\nID\n\xa0\x40\nEI",
			"\nID\n\xa0\x40\nEI",
			"\nID\n\xc0\x80\nEI",
			"\nID\n\xc0\x80\nEI",
		} {
			if !bytes.Contains(pdf, []byte(want)) {
				t.Errorf("full=%v: image %d lacks %q", full, i, want)
			}
		}
		if got := bytes.Contains(pdf, []byte("/300 ")); got {
			t.Errorf("full=%v: glyph 300 has a character procedure", full)
		}
		if full && !bytes.Contains(pdf, []byte("/LastChar 255")) {
			t.Error("a full font does not end at code 255")
		}
	}
}
