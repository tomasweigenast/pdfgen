package subset

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// zeroDeltaCmap is a cmap with one format 4 segment that maps codes 1 and 2
// to the glyphs of the same number.
func zeroDeltaCmap() []byte {
	u := func(v ...uint16) []byte {
		var b []byte
		for _, x := range v {
			b = binary.BigEndian.AppendUint16(b, x)
		}
		return b
	}
	var b []byte
	b = append(b, u(0, 1, 3, 1, 0, 12)...)
	b = append(b, u(4, 32, 0, 4, 4, 1, 0)...)
	b = append(b, u(2, 0xFFFF, 0)...) // endCode, pad
	b = append(b, u(1, 0xFFFF)...)    // startCode
	b = append(b, u(0, 1)...)         // idDelta
	b = append(b, u(0, 0)...)         // idRangeOffset
	return b
}

// TestSubsetCmapThatDoesNotReadBack subsets fonts whose cmap has a segment
// that maps codes with a zero delta. The subsetter writes a new cmap for the
// kept glyphs, and the table it writes for such a segment does not read back.
func TestSubsetCmapThatDoesNotReadBack(t *testing.T) {
	fonts := map[string]string{
		"cff":      "testfont.otf",
		"truetype": "testemoji-colr.ttf",
	}
	for name, file := range fonts {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(testutil.ResourcePath(t, file))
			if err != nil {
				t.Fatal(err)
			}
			tables, version, err := readTables(data, 0)
			if err != nil {
				t.Fatal(err)
			}
			tables["cmap"] = zeroDeltaCmap()
			f, err := Parse(writeSFNT(version, tables), 0)
			if err != nil {
				t.Fatal(err)
			}
			out, err := f.Subset([]uint16{0, 1, 2}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			// Composites may pull in extra glyphs.
			if n := numGlyphs(t, out); n < 3 {
				t.Fatalf("glyphs = %d, want at least 3", n)
			}
			if _, err := parseTTF(out); err != nil {
				t.Fatalf("the subset does not parse: %v", err)
			}
		})
	}
}

// TestSubsetCmapThatDoesNotReadBackKeepsOutlines checks that the retry keeps
// the glyph data of the font, not just the glyph count.
func TestSubsetCmapThatDoesNotReadBackKeepsOutlines(t *testing.T) {
	tables, version, err := readTables(testFont(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	want, err := flattenCFF(tables["CFF "], []uint16{5, 3}, false)
	if err != nil {
		t.Fatal(err)
	}
	tables["cmap"] = zeroDeltaCmap()
	f, err := Parse(writeSFNT(version, tables), 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset([]uint16{0, 5, 3}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sub, _, err := readTables(out, 0)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := parseCFFLayout(sub["CFF "])
	if err != nil {
		t.Fatal(err)
	}
	if len(layout.items) != 3 {
		t.Fatalf("charstrings = %d, want 3", len(layout.items))
	}
	for i := range want {
		if !bytes.Equal(layout.items[i+1], want[i]) {
			t.Errorf("charstring %d does not match the source", i+1)
		}
	}
}

// The font of the system that triggered the failure is not part of the
// repository.
func TestSubsetSourceHanFromEnv(t *testing.T) {
	path := os.Getenv("PDFGEN_TEST_CJK_OTF")
	if path == "" {
		t.Skip("PDFGEN_TEST_CJK_OTF is not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Subset([]uint16{0, 1, 2, 3}, Options{}); err != nil {
		t.Fatal(err)
	}
}
