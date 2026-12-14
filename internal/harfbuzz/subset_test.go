//go:build cgo

package harfbuzz

import (
	"encoding/binary"
	"slices"
	"testing"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestSubset(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		index      int
		flags      SubsetFlags
	}{
		{"TrueType", trueType, 0, 0},
		{"CFF", "../../testdata/resources/vertical/vertcff.otf", 0, DesubroutinizeCFF},
		{"TTC", "testdata/vertical.ttc", 1, 0},
		{"retain GIDs", trueType, 0, RetainGIDs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := readFixture(t, tc.path)
			collection, err := sfnt.ParseCollection(data)
			if err != nil {
				t.Fatal(err)
			}
			original, err := collection.Font(tc.index)
			if err != nil {
				t.Fatal(err)
			}
			face := openTestFace(t, data, uint32(tc.index))
			var gids []uint32
			for _, r := range "BA" {
				id, err := original.GlyphIndex(nil, r)
				if err != nil || id == 0 {
					t.Fatalf("GlyphIndex(%q) = %d, %v", r, id, err)
				}
				gids = append(gids, uint32(id))
			}
			subset, err := NewSubset(face, []uint32{gids[0], 0, gids[1]}, tc.flags|DropLayout)
			if err != nil {
				t.Fatal(err)
			}
			defer subset.Close()
			out, err := subset.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			subset.Close()
			if _, err := subset.Bytes(); err != ErrClosed {
				t.Fatalf("Bytes after Close = %v", err)
			}
			if hasTable(out, "GSUB") {
				t.Fatal("subset retained GSUB")
			}
			reparsed, err := sfnt.Parse(out)
			if err != nil {
				t.Fatal(err)
			}
			wantCount := 3
			if tc.flags&RetainGIDs != 0 {
				wantCount = 1 + int(slices.Max(gids))
			}
			if got := reparsed.NumGlyphs(); got != wantCount {
				t.Fatalf("subset has %d glyphs, want %d", got, wantCount)
			}
			for i, r := range "BA" {
				id, err := reparsed.GlyphIndex(nil, r)
				want := sfnt.GlyphIndex(i + 1)
				if tc.flags&RetainGIDs != 0 {
					want = sfnt.GlyphIndex(gids[i])
				}
				if err != nil || id != want {
					t.Fatalf("subset GlyphIndex(%q) = %d, %v, want %d", r, id, err, want)
				}
				size := fixed.I(1000)
				oldOutline, err := original.LoadGlyph(nil, sfnt.GlyphIndex(gids[i]), size, nil)
				if err != nil {
					t.Fatal(err)
				}
				newOutline, err := reparsed.LoadGlyph(nil, id, size, nil)
				if err != nil || len(newOutline) == 0 || !slices.Equal(newOutline, oldOutline) {
					t.Fatalf("outline for %q = %v, %v, want %v", r, newOutline, err, oldOutline)
				}
			}
		})
	}
}

func TestSubsetHinting(t *testing.T) {
	data := readFixture(t, "testdata/dejavu.ttf")
	if !hasTable(data, "fpgm") {
		t.Fatal("test font lacks hinting")
	}
	face := openTestFace(t, data, 0)
	for _, flags := range []SubsetFlags{0, KeepHinting} {
		subset, err := NewSubset(face, []uint32{1}, flags)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(subset.Close)
		out, err := subset.Bytes()
		if err != nil || hasTable(out, "fpgm") != (flags == KeepHinting) {
			t.Fatalf("subset hinting flags %d: %v", flags, err)
		}
	}
}

func hasTable(data []byte, tag string) bool {
	count := int(binary.BigEndian.Uint16(data[4:]))
	for i := range count {
		if string(data[12+16*i:16+16*i]) == tag {
			return true
		}
	}
	return false
}
