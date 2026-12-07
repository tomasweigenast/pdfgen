package subset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"reflect"
	"testing"

	gtfont "github.com/go-text/typesetting/font"
)

// cidFontData reads cid.otf: a CID-keyed CFF font of 8 glyphs whose CIDs are
// not their indices. Glyphs 0 to 2 use Font DICT 0, 3 and 4 Font DICT 1, and
// 5 to 7 Font DICT 2. Every glyph but .notdef calls a global subroutine and
// local subroutine 0 of its Font DICT, which draws something different in
// each Font DICT. Glyph 1 declares hints.
func cidFontData(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/cid.otf")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func cidFont(t *testing.T) *Font {
	t.Helper()
	f, err := Parse(cidFontData(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// cidTable returns the parsed CFF table of a CID-keyed sfnt.
func cidTable(t *testing.T, sfnt []byte) (*cidCFF, []byte) {
	t.Helper()
	tables, _, err := readTables(sfnt, 0)
	if err != nil {
		t.Fatal(err)
	}
	table := tables["CFF "]
	if !isCIDKeyed(table) {
		t.Fatal("the CFF table is not CID-keyed")
	}
	c, err := parseCIDCFF(table)
	if err != nil {
		t.Fatal(err)
	}
	return c, table
}

// outlines returns the outline of each glyph of an sfnt as go-text reads
// it.
func outlines(t *testing.T, sfnt []byte) []gtfont.GlyphOutline {
	t.Helper()
	face, err := gtfont.ParseTTF(bytes.NewReader(sfnt))
	if err != nil {
		t.Fatal(err)
	}
	var out []gtfont.GlyphOutline
	for g := 0; g < numGlyphs(t, sfnt); g++ {
		o, ok := face.GlyphDataOutline(gtfont.GID(g))
		if !ok {
			t.Fatalf("no outline for glyph %d", g)
		}
		out = append(out, o)
	}
	return out
}

// topValue returns the integer operand of a Top DICT operator.
func topValue(c *cidCFF, op int) (int, bool) {
	for _, e := range c.top {
		if e.op == op && len(e.values) > 0 {
			return e.values[0], true
		}
	}
	return 0, false
}

func TestParseAcceptsCIDKeyedCFF(t *testing.T) {
	f := cidFont(t)
	if !f.IsCFF() || f.NumGlyphs() != 8 {
		t.Errorf("IsCFF = %v, glyphs = %d, want CFF with 8 glyphs", f.IsCFF(), f.NumGlyphs())
	}
}

func TestSubsetCIDKeyedKeepsTheFontDictsOfItsGlyphs(t *testing.T) {
	glyphs := []uint16{0, 6, 1, 0, 3}
	out, err := cidFont(t).Subset(glyphs, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if string(out[:4]) != "OTTO" || numGlyphs(t, out) != len(glyphs) {
		t.Fatalf("version %q, %d glyphs; want OTTO and %d glyphs", out[:4], numGlyphs(t, out), len(glyphs))
	}
	c, table := cidTable(t, out)
	if len(c.charStrings) != len(glyphs) {
		t.Fatalf("charstrings = %d, want %d", len(c.charStrings), len(glyphs))
	}
	// Font DICTs are renumbered in the order of their first glyph.
	if want := []byte{0, 1, 0, 0, 2}; !bytes.Equal(c.fdSelect, want) {
		t.Errorf("FDSelect = %v, want %v", c.fdSelect, want)
	}
	if len(c.fds) != 3 {
		t.Fatalf("Font DICTs = %d, want 3", len(c.fds))
	}
	names := []string{"CIDTest-FD0", "CIDTest-FD2", "CIDTest-FD1"}
	for i, fd := range c.fds {
		if fd.local != nil {
			t.Errorf("Font DICT %d keeps local subroutines", i)
		}
		if !bytes.Contains(table, []byte(names[i])) {
			t.Errorf("Font DICT name %q missing", names[i])
		}
	}
	if len(c.global) != 0 {
		t.Errorf("global subroutines = %d, want none", len(c.global))
	}
	if n, ok := topValue(c, cffOpCIDCount); !ok || n != len(glyphs) {
		t.Errorf("CIDCount = %d (%v), want %d", n, ok, len(glyphs))
	}
	if c.top[0].op != cffOpROS {
		t.Error("ROS is not the first Top DICT operator")
	}
	for _, op := range []int{cffOpUniqueID, cffOpXUID, cffOpUIDBase, cffOpPrivate, cffOpEncoding} {
		if _, ok := topValue(c, op); ok {
			t.Errorf("Top DICT keeps operator %d", op)
		}
	}
}

func TestSubsetCIDKeyedGivesEachGlyphItsIndexAsCID(t *testing.T) {
	out, err := cidFont(t).Subset([]uint16{0, 6, 1, 0, 3}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	c, table := cidTable(t, out)
	off, _ := topValue(c, cffOpCharset)
	charset, err := cffCharset(table, off, len(c.charStrings))
	if err != nil {
		t.Fatal(err)
	}
	var cids []int
	switch charset[0] {
	case 0:
		for i := 1; i+1 < len(charset); i += 2 {
			cids = append(cids, int(binary.BigEndian.Uint16(charset[i:])))
		}
	case 2:
		for i := 1; i+3 < len(charset); i += 4 {
			first, left := int(binary.BigEndian.Uint16(charset[i:])), int(binary.BigEndian.Uint16(charset[i+2:]))
			for cid := first; cid <= first+left; cid++ {
				cids = append(cids, cid)
			}
		}
	default:
		t.Fatalf("charset format %d", charset[0])
	}
	if want := []int{1, 2, 3, 4}; !reflect.DeepEqual(cids, want) {
		t.Errorf("CIDs of glyphs 1.. = %v, want %v", cids, want)
	}
}

func TestSubsetCIDKeyedDrawsTheSourceGlyphs(t *testing.T) {
	source := outlines(t, cidFontData(t))
	glyphs := []uint16{0, 7, 1, 4, 5, 3, 2, 6}
	for _, opts := range []Options{{}, {Hinting: true}, {KeepCharStrings: true}, {KeepNotdef: true}, {KeepNotdef: true, KeepCharStrings: true}} {
		out, err := cidFont(t).Subset(glyphs, opts)
		if err != nil {
			t.Fatal(err)
		}
		got := outlines(t, out)
		for i, g := range glyphs {
			if g == 0 && !opts.KeepNotdef {
				if len(got[i].Segments) != 0 {
					t.Errorf("%+v: .notdef is not empty", opts)
				}
				continue
			}
			if !reflect.DeepEqual(got[i], source[g]) {
				t.Errorf("%+v: glyph %d (source %d) differs:\n got %v\nwant %v", opts, i, g, got[i], source[g])
			}
		}
	}
}

func TestSubsetCIDKeyedCharStringsAreFlattened(t *testing.T) {
	glyphs := []uint16{0, 1, 3, 5}
	_, source := cidTable(t, cidFontData(t))
	src, _ := parseCIDCFF(source)
	for _, hinting := range []bool{false, true} {
		out, err := cidFont(t).Subset(glyphs, Options{Hinting: hinting, KeepNotdef: true})
		if err != nil {
			t.Fatal(err)
		}
		c, _ := cidTable(t, out)
		for i, g := range glyphs {
			want, err := flattenCharString(src.charStrings[g], cffSubrs{src.global, src.fds[src.fdSelect[g]].local}, hinting)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(c.charStrings[i], want) {
				t.Errorf("hinting %v, glyph %d: %s, want %s", hinting, g, charStringText(t, c.charStrings[i]), charStringText(t, want))
			}
		}
		text := charStringText(t, c.charStrings[1])
		if hinted := bytes.Contains([]byte(text), []byte("hintmask")); hinted != hinting {
			t.Errorf("hinting %v: glyph 1 is %s", hinting, text)
		}
	}
}

func TestSubsetCIDKeyedKeepsSubroutinesWhenAsked(t *testing.T) {
	out, err := cidFont(t).Subset([]uint16{0, 3, 5}, Options{KeepCharStrings: true})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := cidTable(t, out)
	if len(c.global) != 1 {
		t.Errorf("global subroutines = %d, want 1", len(c.global))
	}
	for i, fd := range c.fds {
		if len(fd.local) != 1 {
			t.Errorf("Font DICT %d: local subroutines = %d, want 1", i, len(fd.local))
		}
	}
}

func TestSubsetCIDKeyedOfOneGlyph(t *testing.T) {
	out, err := cidFont(t).Subset([]uint16{0}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := cidTable(t, out); len(c.charStrings) != 1 {
		t.Errorf("charstrings = %d, want 1", len(c.charStrings))
	}
	outlines(t, out)
}

func TestSubsetCIDKeyedBlank(t *testing.T) {
	out, err := cidFont(t).Subset([]uint16{0, 1, 4}, Options{Blank: true})
	if err != nil {
		t.Fatal(err)
	}
	for i, o := range outlines(t, out) {
		if len(o.Segments) != 0 {
			t.Errorf("glyph %d is not empty", i)
		}
	}
	full, err := FullBlank(cidFontData(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := outlines(t, full); len(got) != 8 {
		t.Errorf("FullBlank glyphs = %d, want 8", len(got))
	}
}

func TestSubsetCIDKeyedFallsBackOnCharStringsThatCannotBeFlattened(t *testing.T) {
	data := cidFontData(t)
	tables, version, err := readTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Local subroutine 0 of Font DICT 1 computes with an arithmetic
	// operator, which flattening does not follow.
	table := bytes.Clone(tables["CFF "])
	c, err := parseCIDCFF(table)
	if err != nil {
		t.Fatal(err)
	}
	subr := c.fds[1].local[0]
	at := bytes.Index(table, subr)
	patched := []byte{140, 141, 12, 10, 12, 18, 11} // 1 2 add drop return
	copy(table[at:], patched)
	for i := len(patched); i < len(subr); i++ {
		table[at+i] = 11
	}
	tables["CFF "] = table
	f, err := Parse(writeSFNT(version, tables), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Subset([]uint16{0, 3}, Options{}); !errors.Is(err, ErrCharStrings) {
		t.Errorf("err = %v, want ErrCharStrings", err)
	}
	if _, err := f.Subset([]uint16{0, 1}, Options{}); err != nil {
		t.Errorf("glyph of another Font DICT: %v", err)
	}
	if _, err := f.Subset([]uint16{0, 3}, Options{KeepCharStrings: true}); err != nil {
		t.Errorf("KeepCharStrings: %v", err)
	}
}

func TestParseRejectsBadFDSelect(t *testing.T) {
	data := cidFontData(t)
	tables, version, _ := readTables(data, 0)
	c, table := cidTable(t, data)
	off, _ := topValue(c, cffOpFDSelect)
	for name, patch := range map[string]func([]byte){
		"Font DICT out of range": func(b []byte) { b[off+5] = 9 },
		"first range not at 0":   func(b []byte) { b[off+4] = 1 },
		"unknown format":         func(b []byte) { b[off] = 7 },
	} {
		bad := bytes.Clone(table)
		patch(bad)
		tables["CFF "] = bad
		if _, err := Parse(writeSFNT(version, tables), 0); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: err = %v, want ErrUnsupported", name, err)
		}
	}
}

func TestSubsetCIDKeyedIsMuchSmallerThanASystemFont(t *testing.T) {
	var data []byte
	for _, p := range []string{
		"/System/Library/Fonts/Hiragino Sans GB.ttc",
		"/System/Library/Fonts/AppleSDGothicNeo.ttc",
	} {
		if b, err := os.ReadFile(p); err == nil {
			data = b
			break
		}
	}
	if data == nil {
		t.Skip("no CID-keyed system font")
	}
	full, err := Full(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	tables, _, _ := readTables(full, 0)
	if !isCIDKeyed(tables["CFF "]) {
		t.Skip("the system font is not CID-keyed")
	}
	f, err := Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset([]uint16{0, 100, 200, 300, 400}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out)*100 > len(full) {
		t.Errorf("subset of %d bytes, font of %d", len(out), len(full))
	}
	outlines(t, out)
}

func TestSubsetCIDKeyedSizeIsBounded(t *testing.T) {
	c, _ := cidTable(t, cidFontData(t))
	c.charStrings[0] = bytes.Repeat([]byte{139, 139, 21}, 1000) // 0 0 rmoveto
	c.charStrings[0] = append(c.charStrings[0], 14)
	glyphs := make([]uint16, 8000)
	if _, err := c.subset(glyphs, Options{KeepNotdef: true}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
	if _, err := c.subset(glyphs[:100], Options{KeepNotdef: true}); err != nil {
		t.Errorf("a hundred .notdef glyphs: %v", err)
	}
}

func TestParseRejectsCIDKeyedDataOutsideTheTable(t *testing.T) {
	// Subsets write offsets as 32-bit operands, which are easy to patch.
	sub, err := cidFont(t).Subset([]uint16{0, 3}, Options{KeepCharStrings: true})
	if err != nil {
		t.Fatal(err)
	}
	tables, version, _ := readTables(sub, 0)
	c, table := cidTable(t, sub)
	fdArray, _ := topValue(c, cffOpFDArray)
	dicts, _, err := cffIndex(table, fdArray)
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := parseDict(dicts[0])
	for _, e := range entries {
		if e.op != cffOpPrivate {
			continue
		}
		size, private := e.values[0], e.values[1]
		at := bytes.Index(table, dicts[0]) + bytes.Index(dicts[0], e.operands)
		for name, patch := range map[string]func([]byte){
			// The offset operand of Private, after the size operand.
			"Private DICT": func(b []byte) { binary.BigEndian.PutUint32(b[at+6:], uint32(len(b))) },
			// The Subrs operand, the last of the Private DICT.
			"local subroutines": func(b []byte) { binary.BigEndian.PutUint32(b[private+size-5:], 1<<20) },
		} {
			bad := bytes.Clone(table)
			patch(bad)
			tables["CFF "] = bad
			if _, err := Parse(writeSFNT(version, tables), 0); !errors.Is(err, ErrUnsupported) {
				t.Errorf("%s outside the table: err = %v, want ErrUnsupported", name, err)
			}
		}
		return
	}
	t.Fatal("no Private DICT in Font DICT 0")
}

func TestCFFIndexEndingAtTheEndOfTheData(t *testing.T) {
	// One empty item: count 1, offset size 1, offsets 1 and 1.
	items, end, err := cffIndex([]byte{0, 1, 1, 1, 1}, 0)
	if err != nil || len(items) != 1 || len(items[0]) != 0 || end != 5 {
		t.Errorf("items %q, end %d, err %v", items, end, err)
	}
	if _, _, err := cffIndex([]byte{0, 1, 1, 1}, 0); err == nil {
		t.Error("an INDEX missing its last offset was accepted")
	}
}
