package subset

import (
	"encoding/binary"
	"os"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil/heapbudget"
)

// glyphSetFonts are the fonts FuzzSubsetGlyphSets picks from: TrueType and
// CFF outlines, CID-keyed and name-keyed CFF, hinted fonts, a font with local
// subroutines, and variable fonts with glyf and CFF2 outlines.
var glyphSetFonts = []string{
	"testdata/hinted.otf",
	"testdata/subrs.otf",
	"testdata/cid.otf",
	"testdata/named.otf",
	"testdata/variable.ttf",
	"testdata/variable.otf",
	"testdata/variable-700.ttf",
	"../../../../testdata/resources/testfont.otf",
	"../../../../testdata/resources/roboto-flex/RobotoFlex-Subset.ttf",
}

// FuzzSubsetGlyphSets subsets arbitrary glyph sets of the seed fonts: any
// order, duplicates and indices beyond the font. A subset is either an error
// or a font that parses back and keeps every requested glyph.
func FuzzSubsetGlyphSets(f *testing.F) {
	fonts := make([][]byte, len(glyphSetFonts))
	for i, name := range glyphSetFonts {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatalf("read font seed %q: %v", name, err)
		}
		fonts[i] = data
		for opts := range byte(8) {
			f.Add(byte(i), opts, glyphBytes(0, 1, 2, 3))
			f.Add(byte(i), opts, glyphBytes(0, 5, 5, 1, 0xFFFF))
			f.Add(byte(i), opts, glyphBytes(7, 3, 2))
		}
	}
	f.Fuzz(func(t *testing.T, sel, flags byte, glyphs []byte) {
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		defer watchExecution(t, timeLimit(fuzzExecLimit))()
		if len(glyphs) > 1024 {
			t.Skip()
		}
		data := fonts[int(sel)%len(fonts)]
		font, err := Parse(data, 0)
		if err != nil {
			t.Fatalf("seed font %d does not parse: %v", int(sel)%len(fonts), err)
		}
		ids := make([]uint16, 0, len(glyphs)/2)
		for i := 0; i+1 < len(glyphs); i += 2 {
			ids = append(ids, binary.BigEndian.Uint16(glyphs[i:]))
		}
		opts := Options{
			Hinting:         flags&1 != 0,
			KeepNotdef:      flags&2 != 0,
			KeepCharStrings: flags&4 != 0,
			Blank:           flags&8 != 0,
		}
		out, err := font.Subset(ids, opts)
		if err != nil {
			return
		}
		if _, err := parseTTF(out); err != nil {
			t.Fatalf("%+v: the subset of %v does not parse: %v", opts, ids, err)
		}
		n, err := GlyphCount(out, 0)
		if err != nil {
			t.Fatalf("%+v: counting the glyphs of the subset of %v: %v", opts, ids, err)
		}
		if n < len(ids) {
			t.Fatalf("%+v: the subset of %v has %d glyphs", opts, ids, n)
		}
	})
}

func glyphBytes(ids ...uint16) []byte {
	out := make([]byte, 2*len(ids))
	for i, id := range ids {
		binary.BigEndian.PutUint16(out[2*i:], id)
	}
	return out
}
