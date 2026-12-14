package fonts

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
)

// sfntTableRange returns the offset and length of a table in an sfnt font.
func sfntTableRange(t *testing.T, data []byte, tag string) (off, length int) {
	t.Helper()
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := 0; i < n; i++ {
		rec := data[12+16*i:]
		if string(rec[:4]) == tag {
			return int(binary.BigEndian.Uint32(rec[8:])), int(binary.BigEndian.Uint32(rec[12:]))
		}
	}
	t.Fatalf("table %q not found", tag)
	return 0, 0
}

// glyfOffsets returns the 'glyf' table and loca offsets of a font, or false
// when its loca table does not parse.
func glyfOffsets(t *testing.T, face *Face) ([]byte, []uint32, bool) {
	t.Helper()
	raw := func(tag string) []byte {
		b, err := face.loader.RawTable(opentype.MustNewTag(tag))
		if err != nil {
			t.Fatalf("%s: %v", tag, err)
		}
		return b
	}
	head, maxp, loca, glyf := raw("head"), raw("maxp"), raw("loca"), raw("glyf")
	count := int(binary.BigEndian.Uint16(maxp[4:]))
	offsets, err := tables.ParseLoca(loca, count, binary.BigEndian.Uint16(head[50:]) != 0)
	return glyf, offsets, err == nil
}

// glyfAccepted reports whether the eager parser accepts the whole 'glyf'
// table of a font.
func glyfAccepted(t *testing.T, face *Face) bool {
	t.Helper()
	glyf, offsets, ok := glyfOffsets(t, face)
	if !ok {
		return false
	}
	_, err := tables.ParseGlyf(glyf, offsets)
	return err == nil
}

// Glyphs past the last one report neither an outline nor extents, for TrueType
// and CFF fonts alike, and do not panic.
func TestGlyphOutOfRangeWithoutOutline(t *testing.T) {
	for _, name := range []string{"caps/testcaps.ttf", "testfont.otf"} {
		face, err := NewFace(readResource(t, name), 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		n := numGlyphs(t, face)
		for _, gid := range []int{n, n + 1, 0xFFFF} {
			if _, ok := face.GoText.GlyphDataOutline(font.GID(gid)); ok {
				t.Errorf("%s: glyph %d: outline reported for an out-of-range glyph", name, gid)
			}
			if _, ok := face.GoText.GlyphExtents(font.GID(gid)); ok {
				t.Errorf("%s: glyph %d: extents reported for an out-of-range glyph", name, gid)
			}
		}
	}
}

// A malformed glyph has an empty outline, and every other simple glyph keeps
// its outline. Single bytes of real tables are corrupted so both malformed and
// well-formed glyphs, simple and composite, are covered.
func TestGlyfMalformedGlyphOnlyEmptiesItself(t *testing.T) {
	for _, tc := range []struct{ name, file string }{
		{"caps", "caps/testcaps.ttf"},
		{"emoji", "testemoji-colr.ttf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := readResource(t, tc.file)
			ref, err := NewFace(base, 0)
			if err != nil {
				t.Fatal(err)
			}
			off, length := sfntTableRange(t, base, "glyf")
			var malformed, kept int
			const cases = 40
			for i := 0; i < cases; i++ {
				at := off + i*length/cases
				for _, xor := range []byte{0x01, 0xff} {
					data := bytes.Clone(base)
					data[at] ^= xor
					face, err := NewFace(data, 0)
					if err != nil {
						t.Fatalf("byte %d ^ %#x: NewFace: %v", at-off, xor, err)
					}
					glyf, loca, ok := glyfOffsets(t, face)
					if !ok {
						t.Fatalf("byte %d ^ %#x: loca does not parse", at-off, xor)
					}
					for gid := 0; gid+1 < len(loca); gid++ {
						start, end := loca[gid], loca[gid+1]
						got, ok := face.GoText.GlyphDataOutline(font.GID(gid))
						if !ok {
							t.Fatalf("byte %d ^ %#x: glyph %d has no outline", at-off, xor, gid)
						}
						if start == end {
							continue
						}
						if _, _, err := tables.ParseGlyph(glyf[start:end]); err != nil {
							malformed++
							if len(got.Segments) != 0 {
								t.Fatalf("byte %d ^ %#x: malformed glyph %d has %d segments", at-off, xor, gid, len(got.Segments))
							}
							continue
						}
						inside := at-off >= int(start) && at-off < int(end)
						simple := int16(binary.BigEndian.Uint16(glyf[start:])) >= 0
						if inside || !simple {
							continue
						}
						kept++
						want, _ := ref.GoText.GlyphDataOutline(font.GID(gid))
						if !reflect.DeepEqual(got, want) {
							t.Fatalf("byte %d ^ %#x: untouched glyph %d changed", at-off, xor, gid)
						}
					}
				}
			}
			if malformed == 0 || kept == 0 {
				t.Errorf("mutations: %d malformed glyphs, %d untouched glyphs; want both", malformed, kept)
			}
		})
	}
}

// A font whose 'glyf' table is invalid still loads and is not refused, so it
// remains usable for everything but outlines.
func TestFontWithInvalidGlyfIsNotRefused(t *testing.T) {
	data := truncatedGlyf(t, readResource(t, "caps/testcaps.ttf"))
	if _, err := NewFace(data, 0); err != nil {
		t.Fatalf("NewFace: %v", err)
	}
	if err := addFont(t, data); err != nil {
		t.Errorf("AddFontFace: %v", err)
	}
}
