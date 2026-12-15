package subset

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tdfont "github.com/tdewolff/font"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// checkReducedCmap subsets sf with and without the reduced cmap and fails
// unless both give the same tables, or both fail. It reports whether the
// reduced cmap was used.
func checkReducedCmap(t *testing.T, name string, sf *tdfont.SFNT, glyphs []uint16) bool {
	t.Helper()
	tags := []string{"cmap", "head", "hhea", "hmtx", "maxp"}
	if sf.IsCFF {
		tags = append(tags, "CFF ")
	} else {
		tags = append(tags, "glyf", "loca")
	}
	reduced := withReducedCmap(sf, glyphs)
	if reduced == nil {
		return false
	}
	want, wantErr := subsetSFNT(sf, append([]uint16(nil), glyphs...), tags)
	got, gotErr := subsetSFNT(reduced, append([]uint16(nil), glyphs...), tags)
	if (wantErr == nil) != (gotErr == nil) {
		t.Fatalf("%s %v: error %v with the full cmap, %v with the reduced one", name, glyphs, wantErr, gotErr)
	}
	if wantErr != nil {
		return true
	}
	if len(want.Tables) != len(got.Tables) {
		t.Fatalf("%s %v: %d tables, want %d", name, glyphs, len(got.Tables), len(want.Tables))
	}
	for tag, table := range want.Tables {
		if !bytes.Equal(got.Tables[tag], table) {
			t.Fatalf("%s %v: table %q differs with the reduced cmap", name, glyphs, tag)
		}
	}
	return true
}

// glyphSets returns subsets of a font of n glyphs: .notdef with the glyphs
// of some common characters, and random glyphs.
func glyphSets(sf *tdfont.SFNT, n int, rng *rand.Rand) [][]uint16 {
	var common []uint16
	seen := map[uint16]bool{0: true}
	for _, r := range "Hello, World! 0123 éßñ 漢字かな 한글 — “quotes” ﬁ" {
		if g := sf.GlyphIndex(r); g != 0 && !seen[g] {
			seen[g] = true
			common = append(common, g)
		}
	}
	sets := [][]uint16{{0}, append([]uint16{0}, common...)}
	for _, size := range []int{1, 7, 60} {
		set := []uint16{0}
		for range size {
			set = append(set, uint16(rng.Intn(n)))
		}
		sets = append(sets, set)
	}
	return sets
}

func checkReducedCmapFont(t *testing.T, name string, data []byte, rng *rand.Rand) (used int) {
	t.Helper()
	faces := 1
	if len(data) >= 12 && string(data[:4]) == "ttcf" {
		faces = int(binary.BigEndian.Uint32(data[8:]))
	}
	for index := range faces {
		f, err := Parse(data, index)
		if err != nil {
			continue
		}
		n := int(f.sfnt.Maxp.NumGlyphs)
		for _, glyphs := range glyphSets(f.sfnt, n, rng) {
			if checkReducedCmap(t, name, f.sfnt, glyphs) {
				used++
			}
		}
	}
	return used
}

// The subset written through a reduced cmap is the subset written through
// the whole cmap, byte for byte.
func TestReducedCmapKeepsTheSubset(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	names := []string{"testdata/cid.otf", "testdata/hinted.otf", "testdata/named.otf", "testdata/subrs.otf", "testdata/variable-700.ttf"}
	for _, name := range []string{"caps/testcaps.ttf", "testfont.otf", "testemoji-colr.ttf"} {
		names = append(names, testutil.ResourcePath(t, name))
	}
	used := 0
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		used += checkReducedCmapFont(t, name, data, rng)
	}
	if used == 0 {
		t.Fatal("no subset used the reduced cmap")
	}
}

// TestReducedCmapKeepsTheSubsetOfSystemFonts checks the installed fonts
// when PDFGEN_TEST_SYSTEM_FONTS is set to a list of directories.
func TestReducedCmapKeepsTheSubsetOfSystemFonts(t *testing.T) {
	dirs := os.Getenv("PDFGEN_TEST_SYSTEM_FONTS")
	if dirs == "" {
		t.Skip("PDFGEN_TEST_SYSTEM_FONTS is not set")
	}
	rng := rand.New(rand.NewSource(1))
	var fonts, used int
	for _, dir := range filepath.SplitList(dirs) {
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".ttf", ".otf", ".ttc", ".otc":
			default:
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			fonts++
			used += checkReducedCmapFont(t, path, data, rng)
			return nil
		})
	}
	t.Logf("%d font files, %d subsets through a reduced cmap", fonts, used)
}

// mixedCmap returns a cmap with subtables of formats 0, 4, 6, 12 and 14 in
// which some characters map to different glyphs in different subtables, for
// a font of n glyphs.
func mixedCmap(n int) []byte {
	be := binary.BigEndian
	var subtables [][]byte
	var records [][2]uint16

	// Format 0: 'A'..'Z' to glyphs 1.., the rest to .notdef.
	f0 := be.AppendUint16(nil, 0)
	f0 = be.AppendUint16(f0, 262)
	f0 = be.AppendUint16(f0, 0)
	ids := make([]byte, 256)
	for r := 'A'; r <= 'Z'; r++ {
		ids[r] = byte(1 + (r-'A')%rune(n-1))
	}
	f0 = append(f0, ids...)
	subtables, records = append(subtables, f0), append(records, [2]uint16{1, 0})

	// Format 4: 'A'..'F' through glyphIdArray to other glyphs than format
	// 0, 'a'..'z' by delta, and the closing segment.
	const segs = 3
	f4 := be.AppendUint16(nil, 4)
	f4 = be.AppendUint16(f4, 0) // length, set below
	f4 = be.AppendUint16(f4, 0)
	f4 = be.AppendUint16(f4, 2*segs)
	f4 = append(f4, 0, 4, 0, 1, 0, 2) // search fields, not read
	for _, end := range []uint16{'F', 'z', 0xFFFF} {
		f4 = be.AppendUint16(f4, end)
	}
	f4 = be.AppendUint16(f4, 0)
	for _, start := range []uint16{'A', 'a', 0xFFFF} {
		f4 = be.AppendUint16(f4, start)
	}
	for _, delta := range []int16{0, int16(1 - 'a'), 1} {
		f4 = be.AppendUint16(f4, uint16(delta))
	}
	for _, offset := range []uint16{2 * segs, 0, 0} {
		f4 = be.AppendUint16(f4, offset)
	}
	for i := range 6 {
		f4 = be.AppendUint16(f4, uint16((n-1-i)%n))
	}
	be.PutUint16(f4[2:], uint16(len(f4)))
	subtables, records = append(subtables, f4), append(records, [2]uint16{3, 1})

	// Format 6: digits, one of them to the glyph format 0 gives 'A'.
	f6 := be.AppendUint16(nil, 6)
	f6 = be.AppendUint16(f6, 10+2*10)
	f6 = be.AppendUint16(f6, 0)
	f6 = be.AppendUint16(f6, '0')
	f6 = be.AppendUint16(f6, 10)
	for i := range 10 {
		f6 = be.AppendUint16(f6, uint16(1+i%(n-1)))
	}
	subtables, records = append(subtables, f6), append(records, [2]uint16{1, 0})

	// Format 12: 'A'..'C' to a third set of glyphs, and an astral range.
	f12 := be.AppendUint16(nil, 12)
	f12 = be.AppendUint16(f12, 0)
	f12 = be.AppendUint32(f12, 16+12*2)
	f12 = be.AppendUint32(f12, 0)
	f12 = be.AppendUint32(f12, 2)
	for _, g := range [][3]uint32{{'A', 'C', uint32(n / 2)}, {0x1F600, 0x1F603, 1}} {
		f12 = be.AppendUint32(f12, g[0])
		f12 = be.AppendUint32(f12, g[1])
		f12 = be.AppendUint32(f12, g[2])
	}
	subtables, records = append(subtables, f12), append(records, [2]uint16{3, 10})

	// Format 14 without variation selectors.
	f14 := be.AppendUint16(nil, 14)
	f14 = be.AppendUint32(f14, 10)
	f14 = be.AppendUint32(f14, 0)
	subtables, records = append(subtables, f14), append(records, [2]uint16{0, 5})

	out := be.AppendUint16(nil, 0)
	out = be.AppendUint16(out, uint16(len(subtables)))
	offset := 4 + 8*len(subtables)
	for i, s := range subtables {
		out = be.AppendUint16(out, records[i][0])
		out = be.AppendUint16(out, records[i][1])
		out = be.AppendUint32(out, uint32(offset))
		offset += len(s)
	}
	for _, s := range subtables {
		out = append(out, s...)
	}
	return out
}

// The reduced cmap keeps the subset of a font whose subtables of formats 0,
// 4, 6 and 12 map the same characters to different glyphs, next to a format
// 14 one.
func TestReducedCmapKeepsTheSubsetOfMixedSubtables(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, name := range []string{"caps/testcaps.ttf", "testfont.otf"} {
		base, err := Parse(must(os.ReadFile(testutil.ResourcePath(t, name))), 0)
		if err != nil {
			t.Fatal(err)
		}
		n := int(base.sfnt.Maxp.NumGlyphs)
		if n < 8 {
			t.Fatalf("%s has %d glyphs", name, n)
		}
		tables := map[string][]byte{}
		for tag, table := range base.sfnt.Tables {
			tables[tag] = table
		}
		tables["cmap"] = mixedCmap(n)
		version := uint32(0x00010000)
		if base.sfnt.IsCFF {
			version = 0x4F54544F
		}
		f, err := Parse(writeSFNT(version, tables), 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := reflect.ValueOf(f.sfnt.Cmap).Elem().FieldByName("Subtables").Len(); got != 4 {
			// The parser keeps no format 14 subtable.
			t.Fatalf("%s: %d subtables parsed, want 4", name, got)
		}
		sets := glyphSets(f.sfnt, n, rng)
		sets = append(sets, []uint16{0, 1}, []uint16{0, uint16(n / 2), uint16(n - 1)}, []uint16{0, 1, 2, 3, uint16(n - 2)})
		for _, glyphs := range sets {
			if !checkReducedCmap(t, name, f.sfnt, glyphs) {
				t.Fatalf("%s %v: the reduced cmap was not used", name, glyphs)
			}
		}
	}
}

func must(data []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return data
}

// reducedCmap gives each character as many format 12 subtables as it has
// glyphs, and splits long ones: reading them back gives the pairs it was
// given.
func TestReducedCmapRoundTrip(t *testing.T) {
	const numGlyphs = 300
	first := map[rune]uint16{}
	more := map[rune][]uint16{}
	for r := rune(0x41); r < 0x41+3*maxReducedGroups+10; r++ {
		first[2*r] = uint16(r % 7) // every other character: one group each
	}
	first[0x10FFFF] = 299
	more[0x10FFFF] = []uint16{1, 2}
	more[2*0x41] = []uint16{250}
	// Contiguous characters and glyphs share a group.
	for i := rune(0); i < 5; i++ {
		first[0x3000+i] = uint16(100 + i)
	}

	want := map[[2]uint32]bool{}
	for r, g := range first {
		want[[2]uint32{uint32(r), uint32(g)}] = true
		for _, g := range more[r] {
			want[[2]uint32{uint32(r), uint32(g)}] = true
		}
	}

	base, err := Parse(must(os.ReadFile(testutil.ResourcePath(t, "caps/testcaps.ttf"))), 0)
	if err != nil {
		t.Fatal(err)
	}
	maxp := binary.BigEndian.AppendUint32(nil, 0x00010000)
	maxp = binary.BigEndian.AppendUint16(maxp, numGlyphs)
	maxp = append(maxp, make([]byte, 26)...)
	tables := map[string][]byte{}
	for tag, table := range base.sfnt.Tables {
		tables[tag] = table
	}
	tables["maxp"] = maxp
	carrier, err := cmapCarrier(&tdfont.SFNT{Tables: tables}, reducedCmap(first, more))
	if err != nil {
		t.Fatal(err)
	}
	subtables := reflect.ValueOf(carrier.Cmap).Elem().FieldByName("Subtables")
	if subtables.Len() < 4 { // 3 full groups lists plus the layers of 0x10FFFF
		t.Fatalf("%d subtables", subtables.Len())
	}
	got := map[[2]uint32]bool{}
	for i := 0; i < subtables.Len(); i++ {
		all := make([]uint16, numGlyphs)
		for g := range all {
			all[g] = uint16(g)
		}
		reader := &cmapReader{used: all, work: maxCmapWork, add: func(r rune, g uint16) {
			got[[2]uint32{uint32(r), uint32(g)}] = true
		}}
		ok := reader.read(reflect.Indirect(subtables.Index(i).Elem()))
		if !ok {
			t.Fatalf("subtable %d not read", i)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read back %d pairs, want %d", len(got), len(want))
	}
}
