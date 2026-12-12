package subset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"reflect"
	"testing"

	gtfont "github.com/tomasweigenast/pdfgen/internal/gotext/font"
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

func TestSubsetCIDKeyedRepeatedNotdefIsBounded(t *testing.T) {
	c, _ := cidTable(t, cidFontData(t))
	c.charStrings[0] = bytes.Repeat([]byte{139, 139, 21}, 1000) // 0 0 rmoveto
	c.charStrings[0] = append(c.charStrings[0], 14)
	glyphs := make([]uint16, 8000)
	for _, opts := range []Options{{KeepNotdef: true}, {KeepNotdef: true, KeepCharStrings: true}} {
		out, err := c.subset(glyphs, opts)
		if err != nil {
			t.Fatalf("%+v: %v", opts, err)
		}
		if len(out) > c.size+maxFlattenedSize+len(glyphs)*8 {
			t.Errorf("%+v: subset of %d bytes", opts, len(out))
		}
		sub, err := parseCIDCFF(out)
		if err != nil {
			t.Fatal(err)
		}
		if len(sub.charStrings[0]) != len(c.charStrings[0]) || len(sub.charStrings[len(glyphs)-1]) != 1 {
			t.Errorf("%+v: first .notdef of %d bytes, last of %d", opts, len(sub.charStrings[0]), len(sub.charStrings[len(glyphs)-1]))
		}
	}
}

func TestSubsetCIDKeyedWritesSharedSubroutinesOnce(t *testing.T) {
	c, _ := cidTable(t, cidFontData(t))
	// Font DICTs 1 and 2 share the Private DICT and subroutines of 0.
	for _, i := range []int{1, 2} {
		c.fds[i].private, c.fds[i].privateAt, c.fds[i].privateSize = c.fds[0].private, c.fds[0].privateAt, c.fds[0].privateSize
		c.fds[i].local, c.fds[i].localAt = c.fds[0].local, c.fds[0].localAt
	}
	out, err := c.subset([]uint16{0, 3, 5}, Options{KeepCharStrings: true})
	if err != nil {
		t.Fatal(err)
	}
	sub, err := parseCIDCFF(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(sub.fds) != 3 {
		t.Fatalf("Font DICTs = %d, want 3", len(sub.fds))
	}
	for i, fd := range sub.fds {
		if fd.privateAt != sub.fds[0].privateAt || fd.localAt != sub.fds[0].localAt || len(fd.local) != 1 {
			t.Errorf("Font DICT %d: Private DICT at %d, subroutines at %d (%d)", i, fd.privateAt, fd.localAt, len(fd.local))
		}
	}
}

func TestOverlappingLocalSubroutinesAreRejected(t *testing.T) {
	// An INDEX of 1000 empty items, and the INDEXes read at offsets inside
	// its offset array, which overlap it.
	b := []byte{0x03, 0xE8, 1}
	b = append(b, bytes.Repeat([]byte{1}, 1001)...)
	b = append(b, bytes.Repeat([]byte{0}, 8)...)
	one, _, err := cffIndex(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkLocals(map[int][][]byte{0: one}, len(b)); err != nil {
		t.Errorf("one INDEX: %v", err)
	}
	locals := map[int][][]byte{0: one}
	for at := 3; at < 900; at += 2 {
		if l, _, err := cffIndex(b, at); err == nil {
			locals[at] = l
		}
	}
	if err := checkLocals(locals, len(b)); err == nil {
		t.Errorf("%d overlapping INDEXes accepted", len(locals))
	}
}

func TestCIDsOfTheCharset(t *testing.T) {
	cids, err := CIDs(cidFontData(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint16{0, 107, 114, 121, 128, 135, 142, 149}; !reflect.DeepEqual(cids, want) {
		t.Errorf("CIDs = %v, want %v", cids, want)
	}
	if cids, err := CIDs(testFont(t), 0); cids != nil || err != nil {
		t.Errorf("name-keyed font: CIDs %v, err %v", cids, err)
	}
}

func TestFullBlankCIDKeyedKeepsTheCharset(t *testing.T) {
	full, err := FullBlank(cidFontData(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := CIDs(cidFontData(t), 0)
	if got, err := CIDs(full, 0); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("CIDs = %v (%v), want %v", got, err, want)
	}
}

func TestParseFDSelectFormats(t *testing.T) {
	// Format 0 and format 3 with one range per glyph give the same map.
	n := 300
	f0 := []byte{0}
	f3 := binary.BigEndian.AppendUint16([]byte{3}, uint16(n))
	for g := 0; g < n; g++ {
		f0 = append(f0, byte(g%3))
		f3 = binary.BigEndian.AppendUint16(f3, uint16(g))
		f3 = append(f3, byte(g%3))
	}
	f3 = binary.BigEndian.AppendUint16(f3, uint16(n))
	a, err := parseFDSelect(f0, 0, n, 3)
	if err != nil {
		t.Fatal(err)
	}
	b, err := parseFDSelect(f3, 0, n, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) || a[299] != 2 {
		t.Errorf("format 0 %v\nformat 3 %v", a[:9], b[:9])
	}
	if _, err := parseFDSelect(f0[:n], 0, n, 3); err == nil {
		t.Error("a truncated format 0 was accepted")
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

func TestCIDsOfRangeCharsets(t *testing.T) {
	data := cidFontData(t)
	tables, version, _ := readTables(data, 0)
	c, table := cidTable(t, data)
	off, _ := topValue(c, cffOpCharset)
	raw, err := cffCharset(table, off, len(c.charStrings))
	if err != nil || len(raw) < 4 {
		t.Fatalf("charset %v, %v", raw, err)
	}
	// Overwrite the start of the charset with ranges of the same glyphs:
	// CIDs 300 to 302, then 7 to 10.
	for name, ranges := range map[string][]byte{
		"format 1": {1, 1, 0x2C, 2, 0, 7, 3},
		"format 2": {2, 1, 0x2C, 0, 2, 0, 7, 0, 3},
	} {
		if len(ranges) > len(raw) {
			t.Fatalf("%s: charset of %d bytes too short", name, len(raw))
		}
		bad := bytes.Clone(table)
		copy(bad[off:], ranges)
		tables["CFF "] = bad
		cids, err := CIDs(writeSFNT(version, tables), 0)
		if want := []uint16{0, 300, 301, 302, 7, 8, 9, 10}; err != nil || !reflect.DeepEqual(cids, want) {
			t.Errorf("%s: CIDs %v (%v), want %v", name, cids, err, want)
		}
	}
}

func TestCIDsOfDataThatIsNotAFont(t *testing.T) {
	if cids, err := CIDs([]byte("not a font"), 0); cids != nil || err != nil {
		t.Errorf("CIDs %v, err %v", cids, err)
	}
}

func TestCIDsBeyondTheLastCIDAreRejected(t *testing.T) {
	data := cidFontData(t)
	tables, version, _ := readTables(data, 0)
	c, table := cidTable(t, data)
	off, _ := topValue(c, cffOpCharset)
	bad := bytes.Clone(table)
	copy(bad[off:], []byte{2, 0xFF, 0xF0, 0, 100}) // CIDs 65520 to 65620
	tables["CFF "] = bad
	if _, err := CIDs(writeSFNT(version, tables), 0); err == nil {
		t.Error("a charset beyond CID 65535 was accepted")
	}
}

func TestSubsetCIDKeyedKeepsPrivateDictsOfDifferentSizes(t *testing.T) {
	c, _ := cidTable(t, cidFontData(t))
	// Font DICT 1 reads fewer bytes from the offset of the Private DICT of
	// Font DICT 0: the two stay distinct.
	c.fds[1].privateAt = c.fds[0].privateAt
	c.fds[1].privateSize = c.fds[0].privateSize - 1
	c.fds[1].private = c.fds[0].private[:len(c.fds[0].private)-1]
	out, err := c.subset([]uint16{0, 3}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sub, err := parseCIDCFF(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(sub.fds) != 2 || sub.fds[0].privateAt == sub.fds[1].privateAt {
		t.Errorf("the two Private DICTs were merged")
	}
}
