package subset

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	tdfont "github.com/tdewolff/font"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// capsGlyphs are the glyphs .notdef, space, P and p of testcaps.ttf.
var capsGlyphs = []uint16{0, 1, 2, 3}

func capsTables(t *testing.T) (map[string][]byte, uint32) {
	t.Helper()
	data, err := os.ReadFile(testutil.ResourcePath(t, "caps/testcaps.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	tables, version, err := readTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	return tables, version
}

func be16(v ...uint16) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint16(b, x)
	}
	return b
}

// cmapSubtable returns the first subtable of format format in cmap.
func cmapSubtable(t *testing.T, cmap []byte, format uint16) []byte {
	t.Helper()
	n := int(binary.BigEndian.Uint16(cmap[2:]))
	for i := 0; i < n; i++ {
		off := int(binary.BigEndian.Uint32(cmap[4+8*i+4:]))
		if binary.BigEndian.Uint16(cmap[off:]) == format {
			length := int(binary.BigEndian.Uint16(cmap[off+2:]))
			return cmap[off : off+length]
		}
	}
	t.Fatalf("no cmap subtable of format %d", format)
	return nil
}

// format2Subtable is a high-byte mapping (format 2) subtable that maps the
// single-byte codes 0x50 and 0x70 to glyphs 2 and 3, as Mac CJK fonts ship.
func format2Subtable() []byte {
	glyphs := make([]uint16, 256)
	glyphs[0x50], glyphs[0x70] = 2, 3
	var body []byte
	body = append(body, make([]byte, 512)...) // subHeaderKeys: all 0
	// One subHeader: firstCode 0, entryCount 256, idDelta 0, and the
	// glyphIndexArray right after it (idRangeOffset counts from its field).
	body = append(body, be16(0, 256, 0, 2)...)
	body = append(body, be16(glyphs...)...)
	head := be16(2, uint16(6+len(body)), 0)
	return append(head, body...)
}

// cmapWith builds a cmap with the given (platform, encoding, subtable)
// records, each subtable written once.
func cmapWith(records ...any) []byte {
	type rec struct {
		platform, encoding uint16
		data               []byte
	}
	var recs []rec
	for i := 0; i < len(records); i += 3 {
		recs = append(recs, rec{records[i].(uint16), records[i+1].(uint16), records[i+2].([]byte)})
	}
	out := be16(0, uint16(len(recs)))
	off := 4 + 8*len(recs)
	var data []byte
	for _, r := range recs {
		out = append(out, be16(r.platform, r.encoding)...)
		out = binary.BigEndian.AppendUint32(out, uint32(off+len(data)))
		data = append(data, r.data...)
	}
	return append(out, data...)
}

// badKern is a kern table whose only format 0 subtable has a length that does
// not cover its pairs, as some system fonts have.
func badKern(pairs int) []byte {
	b := be16(0, 1)               // version 0, one subtable
	b = append(b, be16(0, 14)...) // subtable version, length without pairs
	b = append(b, 0, 1)           // format 0, horizontal coverage
	b = append(b, be16(uint16(pairs), 0, 0, 0)...)
	for i := 0; i < pairs; i++ {
		b = append(b, be16(2, 3, 0xFF00)...)
	}
	return b
}

// brokenFonts are testcaps.ttf with a table the font parser rejects but a
// subset does not need. The kern table is large, so a subset that embeds it,
// or a whole font, is caught by its size.
func brokenFonts(t *testing.T) map[string][]byte {
	t.Helper()
	fonts := map[string][]byte{}
	edit := func(name string, change func(map[string][]byte)) {
		tables, version := capsTables(t)
		change(tables)
		fonts[name] = writeSFNT(version, tables)
	}
	edit("cmap format 2", func(tables map[string][]byte) {
		format4 := cmapSubtable(t, tables["cmap"], 4)
		tables["cmap"] = cmapWith(uint16(1), uint16(3), format2Subtable(), uint16(3), uint16(1), format4)
	})
	edit("cmap format 2 only", func(tables map[string][]byte) {
		tables["cmap"] = cmapWith(uint16(1), uint16(3), format2Subtable())
	})
	edit("kern bad length", func(tables map[string][]byte) {
		tables["kern"] = badKern(8000)
	})
	edit("unneeded tables", func(tables map[string][]byte) {
		for _, tag := range []string{"morx", "kerx", "feat", "bdat", "bloc", "hdmx", "Zapf", "prop", "meta"} {
			tables[tag] = bytes.Repeat([]byte{0xFF}, 4096)
		}
	})
	edit("bad name", func(tables map[string][]byte) { tables["name"] = []byte{0, 9} })
	edit("bad post", func(tables map[string][]byte) { tables["post"] = []byte{0, 9} })
	edit("bad OS/2", func(tables map[string][]byte) { tables["OS/2"] = []byte{0, 9} })
	edit("bad vhea", func(tables map[string][]byte) {
		tables["vhea"] = []byte{0, 9}
		tables["vmtx"] = make([]byte, 16)
	})
	edit("no cmap", func(tables map[string][]byte) { delete(tables, "cmap") })
	return fonts
}

func TestSubsetFontsWithTablesTheParserRejects(t *testing.T) {
	for name, data := range brokenFonts(t) {
		t.Run(name, func(t *testing.T) {
			f, err := Parse(data, 0)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			out, err := f.Subset(capsGlyphs, Options{})
			if err != nil {
				t.Fatalf("Subset: %v", err)
			}
			if len(out) > 2048 {
				t.Errorf("subset is %d bytes, want at most 2048", len(out))
			}
			if _, err := parseTTF(out); err != nil {
				t.Fatalf("the subset does not parse: %v", err)
			}
			sub, err := tdfont.ParseEmbeddedSFNT(out, 0)
			if err != nil {
				t.Fatal(err)
			}
			if n := int(sub.NumGlyphs()); n != len(capsGlyphs) {
				t.Errorf("glyphs = %d, want %d", n, len(capsGlyphs))
			}
			tables, _, _ := readTables(out, 0)
			for _, tag := range []string{"kern", "morx", "kerx", "feat", "bdat", "bloc", "hdmx", "Zapf", "prop", "meta"} {
				if _, ok := tables[tag]; ok {
					t.Errorf("the subset has a %q table", tag)
				}
			}
			// The outlines are those of the source glyphs.
			orig, _ := capsTables(t)
			src, err := tdfont.ParseSFNT(writeSFNT(0x00010000, orig), 0)
			if err != nil {
				t.Fatal(err)
			}
			for i, g := range capsGlyphs[1:] {
				if !bytes.Equal(sub.Glyf.Get(uint16(i+1)), stripInstructions(src.Glyf.Get(g))) {
					t.Errorf("glyph %d differs from source glyph %d", i+1, g)
				}
			}
		})
	}
}

// TestSubsetKeepsTheUnicodeCmap checks that dropping a cmap subtable the
// parser rejects keeps the Unicode subtable, which some PDF/A validators look
// for, in the subset.
func TestSubsetKeepsTheUnicodeCmap(t *testing.T) {
	f, err := Parse(brokenFonts(t)["cmap format 2"], 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset(capsGlyphs, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sub, err := tdfont.ParseEmbeddedSFNT(out, 0)
	if err != nil {
		t.Fatal(err)
	}
	for r, want := range map[rune]uint16{'P': 2, 'p': 3} {
		if g := sub.GlyphIndex(r); g != want {
			t.Errorf("%q maps to glyph %d in the subset, want %d", r, g, want)
		}
	}
}

func TestSanitizeCmap(t *testing.T) {
	tables, _ := capsTables(t)
	format4 := cmapSubtable(t, tables["cmap"], 4)

	// A cmap the parser reads is kept as it is.
	if got := sanitizeCmap(tables["cmap"]); !bytes.Equal(got, tables["cmap"]) {
		t.Error("a readable cmap was rewritten")
	}
	got := sanitizeCmap(cmapWith(uint16(1), uint16(3), format2Subtable(), uint16(3), uint16(1), format4))
	if want := cmapWith(uint16(3), uint16(1), format4); !bytes.Equal(got, want) {
		t.Errorf("sanitized cmap = % x, want % x", got, want)
	}
	for name, cmap := range map[string][]byte{
		"empty":       nil,
		"bad version": be16(1, 0),
		"truncated":   be16(0, 4),
		"format 2":    cmapWith(uint16(1), uint16(3), format2Subtable()),
		"bad offset":  append(be16(0, 1, 3, 1), 0xFF, 0, 0, 0),
	} {
		if got := sanitizeCmap(cmap); !bytes.Equal(got, emptyCmap) {
			t.Errorf("%s: sanitized cmap = % x, want the empty cmap", name, got)
		}
	}
}

func TestSparseOpensFontsWithTablesTheParserRejects(t *testing.T) {
	for name, data := range brokenFonts(t) {
		t.Run(name, func(t *testing.T) {
			sparse := OpenSparse(data, 0)
			if sparse == nil {
				t.Fatal("OpenSparse declined the font")
			}
			got, err := sparse.Subset(capsGlyphs, Options{})
			if err != nil {
				t.Fatal(err)
			}
			f, err := Parse(data, 0)
			if err != nil {
				t.Fatal(err)
			}
			want, err := f.Subset(capsGlyphs, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Error("the selective subset differs from the regular one")
			}
		})
	}
}

// TestFontsWithBrokenRequiredTablesStillFail checks that only tables a subset
// does not need are dropped: a font with broken outlines or metrics is still
// rejected, and its caller embeds it whole.
func TestFontsWithBrokenRequiredTablesStillFail(t *testing.T) {
	for _, tag := range []string{"head", "hhea", "hmtx", "maxp"} {
		t.Run(tag, func(t *testing.T) {
			tables, version := capsTables(t)
			tables[tag] = []byte{0, 1}
			if _, err := Parse(writeSFNT(version, tables), 0); err == nil {
				t.Error("Parse accepted the font")
			}
		})
	}
}

// macFonts are system fonts with a cmap subtable of format 2 or a kern
// subtable whose length does not cover its pairs.
var macFonts = []struct {
	path  string
	index int
	text  string
}{
	{"/System/Library/Fonts/Supplemental/AppleMyungjo.ttf", 0, "한국어 텍스트"},
	{"/System/Library/Fonts/Helvetica.ttc", 0, "Hello, World"},
	{"/System/Library/Fonts/Supplemental/GillSans.ttc", 0, "Hello, World"},
}

func TestSubsetMacFontsWithTablesTheParserRejects(t *testing.T) {
	for _, mf := range macFonts {
		t.Run(mf.path, func(t *testing.T) {
			data, err := os.ReadFile(mf.path)
			if err != nil {
				t.Skip(err)
			}
			f, err := Parse(data, mf.index)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			glyphs := []uint16{0}
			seen := map[uint16]bool{0: true}
			for _, r := range mf.text {
				if g := f.sfnt.GlyphIndex(r); !seen[g] {
					seen[g] = true
					glyphs = append(glyphs, g)
				}
			}
			if len(glyphs) < 4 {
				t.Fatalf("only %d glyphs found for %q", len(glyphs), mf.text)
			}
			out, err := f.Subset(glyphs, Options{})
			if err != nil {
				t.Fatalf("Subset: %v", err)
			}
			if len(out) > 32<<10 {
				t.Errorf("subset is %d bytes, want at most 32 KiB", len(out))
			}
			if _, err := parseTTF(out); err != nil {
				t.Fatalf("the subset does not parse: %v", err)
			}
		})
	}
}
