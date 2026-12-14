package subset

import (
	"bytes"
	"math"
	"slices"
	"testing"

	gtfont "github.com/tomasweigenast/pdfgen/internal/gotext/font"
	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

func TestOutlineProgram(t *testing.T) {
	outlines := [][]Segment{
		nil,
		{
			{Op: MoveTo, Args: [3][2]float32{{10, 20}}},
			{Op: LineTo, Args: [3][2]float32{{510.5, 20}}},
			{Op: CubeTo, Args: [3][2]float32{{600, 100}, {600, 300}, {510.5, 400.25}}},
			{Op: LineTo, Args: [3][2]float32{{10, 400.25}}},
			{Op: MoveTo, Args: [3][2]float32{{-2000, -1500}}},
			{Op: LineTo, Args: [3][2]float32{{2000, -1500}}},
			{Op: LineTo, Args: [3][2]float32{{0, 1500}}},
		},
		{
			{Op: MoveTo, Args: [3][2]float32{{0, 0}}},
			{Op: QuadTo, Args: [3][2]float32{{300, 600}, {600, 0}}},
		},
	}
	advances := []uint16{500, 620, 700}
	program, err := OutlineProgram(readTestFont(t, "named.otf"), 0, outlines, advances, map[rune]uint16{'A': 1, 'B': 2})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tableTags(t, program), []string{"CFF ", "cmap", "head", "hhea", "hmtx", "maxp"}) {
		t.Errorf("tables %q", tableTags(t, program))
	}
	if n, err := GlyphCount(program, 0); err != nil || n != 3 {
		t.Fatalf("GlyphCount = %d, %v", n, err)
	}
	if got, err := Advances(program, 0); err != nil || !slices.Equal(got, advances) {
		t.Errorf("Advances = %v, %v", got, err)
	}
	if !IsCIDKeyed(program, 0) {
		t.Error("the program is not CID-keyed")
	}
	if cids, err := CIDs(program, 0); err != nil || !slices.Equal(cids, []uint16{0, 1, 2}) {
		t.Errorf("CIDs = %v, %v", cids, err)
	}

	face, err := gtfont.ParseTTF(bytes.NewReader(program))
	if err != nil {
		t.Fatal(err)
	}
	if gid, ok := face.Cmap.Lookup('B'); !ok || gid != 2 {
		t.Errorf("B maps to %d, %v", gid, ok)
	}
	for g, want := range outlines {
		got, ok := face.GlyphDataOutline(gtfont.GID(g))
		if !ok {
			t.Fatalf("glyph %d has no outline", g)
		}
		if len(want) == 0 {
			if len(got.Segments) != 0 {
				t.Errorf("glyph %d has %d segments", g, len(got.Segments))
			}
			continue
		}
		// The segments come in order; go-text adds a line back to the
		// start of each contour.
		at := 0
		for i, w := range want {
			end := w.Args[0]
			switch w.Op {
			case QuadTo:
				end = w.Args[1]
			case CubeTo:
				end = w.Args[2]
			}
			for ; at < len(got.Segments); at++ {
				s := &got.Segments[at]
				p := s.ArgsSlice()[len(s.ArgsSlice())-1]
				wantOp := map[SegmentOp]ot.SegmentOp{MoveTo: ot.SegmentOpMoveTo, LineTo: ot.SegmentOpLineTo, QuadTo: ot.SegmentOpCubeTo, CubeTo: ot.SegmentOpCubeTo}[w.Op]
				if s.Op == wantOp && math.Abs(float64(p.X-end[0])) < 0.01 && math.Abs(float64(p.Y-end[1])) < 0.01 {
					break
				}
			}
			if at == len(got.Segments) {
				t.Fatalf("glyph %d: no segment %d (%v to %v) in %v", g, i, w.Op, end, got.Segments)
			}
			at++
		}
	}
}

func TestOutlineProgramLeavesBadOutlinesEmpty(t *testing.T) {
	nan := float32(math.NaN())
	outlines := [][]Segment{
		nil,
		{{Op: MoveTo, Args: [3][2]float32{{nan, 0}}}, {Op: LineTo, Args: [3][2]float32{{10, 10}}}},
		{{Op: MoveTo, Args: [3][2]float32{{-40000, 0}}}, {Op: LineTo, Args: [3][2]float32{{40000, 10}}}},
		{{Op: 9, Args: [3][2]float32{{1, 1}}}},
	}
	program, err := OutlineProgram(readTestFont(t, "named.otf"), 0, outlines, make([]uint16, 4), nil)
	if err != nil {
		t.Fatal(err)
	}
	face, err := gtfont.ParseTTF(bytes.NewReader(program))
	if err != nil {
		t.Fatal(err)
	}
	for g := range outlines {
		if got, ok := face.GlyphDataOutline(gtfont.GID(g)); !ok || len(got.Segments) != 0 {
			t.Errorf("glyph %d: %d segments, %v", g, len(got.Segments), ok)
		}
	}
}

func TestOutlineProgramRejects(t *testing.T) {
	font := readTestFont(t, "named.otf")
	if _, err := OutlineProgram(font, 0, nil, nil, nil); err == nil {
		t.Error("no glyphs accepted")
	}
	if _, err := OutlineProgram(font, 0, make([][]Segment, 2), make([]uint16, 1), nil); err == nil {
		t.Error("missing advances accepted")
	}
	if _, err := OutlineProgram(font, 0, make([][]Segment, 0x10000), make([]uint16, 0x10000), nil); err == nil {
		t.Error("65536 glyphs accepted")
	}
	if _, err := OutlineProgram([]byte("bad"), 0, make([][]Segment, 1), make([]uint16, 1), nil); err == nil {
		t.Error("bad data accepted")
	}
}
