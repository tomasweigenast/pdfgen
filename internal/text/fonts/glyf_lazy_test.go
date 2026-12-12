package fonts

import (
	"bytes"
	"encoding/binary"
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

// glyfAccepted reports whether the eager parser accepts the 'glyf' table of a
// font. The lazy table must accept exactly the same tables.
func glyfAccepted(t *testing.T, face *Face) bool {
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
	if err != nil {
		return false
	}
	_, err = tables.ParseGlyf(glyf, offsets)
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

// A 'glyf' table the eager parser rejects must leave every glyph without an
// outline in the lazy table, and a table it accepts must leave every glyph with
// one. Single bytes of real tables are corrupted so both outcomes and the
// simple and composite parsing branches are covered.
func TestGlyfLazyAcceptsLikeEagerParse(t *testing.T) {
	for _, tc := range []struct{ name, file string }{
		{"caps", "caps/testcaps.ttf"},
		{"emoji", "testemoji-colr.ttf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := readResource(t, tc.file)
			off, length := sfntTableRange(t, base, "glyf")
			var accepted, rejected int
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
					eager := glyfAccepted(t, face)
					if eager {
						accepted++
					} else {
						rejected++
					}
					for gid := 0; gid < numGlyphs(t, face); gid++ {
						if _, ok := face.GoText.GlyphDataOutline(font.GID(gid)); ok != eager {
							t.Fatalf("byte %d ^ %#x: glyph %d has outline %v, eager parser accepts the table: %v", at-off, xor, gid, ok, eager)
						}
					}
				}
			}
			if accepted == 0 || rejected == 0 {
				t.Errorf("mutations: %d accepted, %d rejected; want both", accepted, rejected)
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
