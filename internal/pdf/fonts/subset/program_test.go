package subset

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

func tableTags(t *testing.T, data []byte) []string {
	t.Helper()
	tables, _, err := readTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	var tags []string
	for tag := range tables {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	return tags
}

func TestProgramKeepsTheTablesOfAPDFFontProgram(t *testing.T) {
	for _, tc := range []struct {
		name    string
		data    []byte
		hinting bool
		want    []string
	}{
		{"CFF", readTestFont(t, "named.otf"), false, []string{"CFF ", "cmap", "head", "hhea", "hmtx", "maxp"}},
		{"TrueType", readTestFont(t, "variable-700.ttf"), false, []string{"cmap", "glyf", "head", "hhea", "hmtx", "loca", "maxp"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Program(tc.data, tc.hinting, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := tableTags(t, out); !slices.Equal(got, tc.want) {
				t.Errorf("tables = %q, want %q", got, tc.want)
			}
			if n, err := GlyphCount(out, 0); err != nil || n < 2 {
				t.Errorf("GlyphCount = %d, %v", n, err)
			}
		})
	}
}

func TestProgramKeepsHintingPrograms(t *testing.T) {
	tables, version, err := readTables(readTestFont(t, "variable-700.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"cvt ", "fpgm", "prep"} {
		tables[tag] = []byte{0, 0, 0, 0}
	}
	data := writeSFNT(version, tables)
	with, err := Program(data, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	without, err := Program(data, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := tableTags(t, with); !slices.Contains(got, "fpgm") || !slices.Contains(got, "prep") || !slices.Contains(got, "cvt ") {
		t.Errorf("hinted tables = %q", got)
	}
	if got := tableTags(t, without); slices.Contains(got, "fpgm") {
		t.Errorf("unhinted tables = %q", got)
	}
}

func TestProgramNumbersCIDsAsGlyphs(t *testing.T) {
	data := cidFontData(t)
	before, err := CIDs(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Equal(before, identityCIDs(len(before))) {
		t.Fatal("the fixture's CIDs are already its glyph indices")
	}
	out, err := Program(data, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := CIDs(out, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(after, identityCIDs(len(before))) {
		t.Errorf("CIDs = %v, want glyph indices", after)
	}
	// The source is not changed.
	if again, _ := CIDs(data, 0); !slices.Equal(again, before) {
		t.Errorf("source CIDs changed to %v", again)
	}
}

func identityCIDs(n int) []uint16 {
	cids := make([]uint16, n)
	for i := range cids {
		cids[i] = uint16(i)
	}
	return cids
}

func TestRenumberCharsetFormats(t *testing.T) {
	for _, tc := range []struct {
		name    string
		charset []byte
		n       int
	}{
		{"format 0", []byte{0, 0, 9, 0, 3, 0, 7}, 4},
		{"format 1, one range", []byte{1, 0, 40, 2}, 4},
		{"format 1, ranges", []byte{1, 0, 9, 0, 0, 20, 1}, 4},
		{"format 2", []byte{2, 1, 0, 0, 2}, 4},
		{"format 1, long", []byte{1, 0, 1, 255, 1, 0, 44}, 302},
		{"only notdef", []byte{0}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := append([]byte{0xAA}, tc.charset...)
			if err := renumberCharset(table, 1, tc.n); err != nil {
				t.Fatal(err)
			}
			if table[0] != 0xAA {
				t.Fatal("bytes before the charset changed")
			}
			raw, err := cffCharset(table, 1, tc.n)
			if err != nil {
				t.Fatal(err)
			}
			if len(raw) > len(tc.charset) {
				t.Fatalf("charset grew from %d to %d bytes", len(tc.charset), len(raw))
			}
			if got := charsetCIDs(raw, tc.n); !slices.Equal(got, identityCIDs(tc.n)) {
				t.Errorf("CIDs = %v", got)
			}
		})
	}
}

// charsetCIDs decodes a charset of n glyphs.
func charsetCIDs(raw []byte, n int) []uint16 {
	cids := []uint16{0}
	if raw[0] == 0 {
		for i := 1; i+1 < len(raw) && len(cids) < n; i += 2 {
			cids = append(cids, binary.BigEndian.Uint16(raw[i:]))
		}
		return cids
	}
	size := 3
	if raw[0] == 2 {
		size = 4
	}
	for i := 1; i+size <= len(raw) && len(cids) < n; i += size {
		first := int(binary.BigEndian.Uint16(raw[i:]))
		left := int(raw[i+2])
		if size == 4 {
			left = int(binary.BigEndian.Uint16(raw[i+2:]))
		}
		for c := first; c <= first+left && len(cids) < n; c++ {
			cids = append(cids, uint16(c))
		}
	}
	return cids
}

func TestProgramRejectsCFF2AndVariations(t *testing.T) {
	for _, name := range []string{"variable.otf", "variable.ttf"} {
		if _, err := Program(readTestFont(t, name), false, nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestProgramRejectsBadData(t *testing.T) {
	data := readTestFont(t, "named.otf")
	for _, bad := range [][]byte{nil, data[:20], bytes.Repeat([]byte{0xFF}, 64)} {
		if _, err := Program(bad, false, nil); err == nil {
			t.Errorf("no error for %d bytes", len(bad))
		}
	}
	tables, version, _ := readTables(data, 0)
	delete(tables, "hmtx")
	if _, err := Program(writeSFNT(version, tables), false, nil); err == nil {
		t.Error("no error without hmtx")
	}
}

func TestAdvances(t *testing.T) {
	data := readTestFont(t, "variable-700.ttf")
	adv, err := Advances(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := GlyphCount(data, 0)
	if len(adv) != n {
		t.Fatalf("%d advances for %d glyphs", len(adv), n)
	}
	tables, version, _ := readTables(data, 0)
	hhea := bytes.Clone(tables["hhea"])
	binary.BigEndian.PutUint16(hhea[34:], 1)
	tables["hhea"] = hhea
	short, err := Advances(writeSFNT(version, tables), 0)
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range short {
		if a != adv[0] {
			t.Errorf("glyph %d advance = %d, want the last full metric %d", i, a, adv[0])
		}
	}
	binary.BigEndian.PutUint16(hhea[34:], 0xFFFF)
	if _, err := Advances(writeSFNT(version, tables), 0); err == nil {
		t.Error("no error for metrics beyond hmtx")
	}
}

func TestProgramMapsCharactersToGlyphs(t *testing.T) {
	chars := map[rune]uint16{'a': 1, 'b': 2, 'c': 3, 'x': 2, 0x1F600: 1, 0xFFFF: 3}
	out, err := Program(readTestFont(t, "variable-700.ttf"), false, chars)
	if err != nil {
		t.Fatal(err)
	}
	tables, _, err := readTables(out, 0)
	if err != nil {
		t.Fatal(err)
	}
	for r, want := range map[rune]uint16{'a': 1, 'b': 2, 'c': 3, 'x': 2, 'd': 0, ' ': 0} {
		if got := lookupFormat4(t, tables["cmap"], r); got != want {
			t.Errorf("GlyphIndex(%q) = %d, want %d", r, got, want)
		}
	}
}

func TestCmapStaysWithinItsSizeLimit(t *testing.T) {
	chars := map[rune]uint16{}
	for i := range 20000 {
		// No two consecutive codes share a delta: one segment each.
		chars[rune(0x4E00+i)] = uint16(1 + (i*7)%20000)
	}
	cmap := characterMap(chars)
	if len(cmap) > 0xFFFF+12 {
		t.Fatalf("cmap is %d bytes", len(cmap))
	}
	tables, version, _ := readTables(readTestFont(t, "variable-700.ttf"), 0)
	tables["cmap"] = cmap
	for i := range 3 {
		r := rune(0x4E00 + i)
		if got := lookupFormat4(t, cmap, r); got != chars[r] {
			t.Errorf("GlyphIndex(%U) = %d, want %d", r, got, chars[r])
		}
	}
	_ = version
}

// lookupFormat4 returns the glyph of r in a cmap whose first subtable is of
// format 4 without idRangeOffset.
func lookupFormat4(t *testing.T, cmap []byte, r rune) uint16 {
	t.Helper()
	sub := cmap[binary.BigEndian.Uint32(cmap[8:]):]
	if binary.BigEndian.Uint16(sub) != 4 || int(binary.BigEndian.Uint16(sub[2:])) != len(sub) {
		t.Fatal("bad format 4 subtable")
	}
	n := int(binary.BigEndian.Uint16(sub[6:])) / 2
	for i := range n {
		end := binary.BigEndian.Uint16(sub[14+2*i:])
		start := binary.BigEndian.Uint16(sub[16+2*n+2*i:])
		delta := binary.BigEndian.Uint16(sub[16+4*n+2*i:])
		if uint16(r) >= start && uint16(r) <= end {
			if end == 0xFFFF {
				return 0
			}
			return uint16(r) + delta
		}
	}
	return 0
}

func TestIsCIDKeyed(t *testing.T) {
	if !IsCIDKeyed(cidFontData(t), 0) {
		t.Error("cid.otf is not CID-keyed")
	}
	for _, name := range []string{"named.otf", "variable-700.ttf"} {
		if IsCIDKeyed(readTestFont(t, name), 0) {
			t.Errorf("%s is CID-keyed", name)
		}
	}
	if IsCIDKeyed(nil, 0) {
		t.Error("no data is CID-keyed")
	}
}
