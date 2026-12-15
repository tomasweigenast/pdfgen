//go:build cgo

package harfbuzz

import (
	"encoding/binary"
	"testing"
)

// maxSubsetGrowth bounds the size of a subset relative to its source font.
// Flattening CFF subroutines may grow the charstrings of the glyphs kept,
// but HarfBuzz bounds the operations it interprets; a subset far larger
// than the whole font is an amplification.
const maxSubsetGrowth = 64

// FuzzSubset subsets fonts with hb-subset, as fonts of documents are subset
// when a PDF is written: hostile fonts must neither crash the process nor
// make a subset out of proportion with the font.
func FuzzSubset(f *testing.F) {
	for _, path := range []string{
		trueType,
		"../../testdata/resources/vertical/vertcff.otf",
		"testdata/vertical.ttc",
		"testdata/hanjp.otf",
		"testdata/inter.ttf",
		"testdata/flex.ttf",
	} {
		f.Add(readFixture(f, path), uint8(0), uint8(0), []byte{1, 2, 3}, float32(0))
	}
	f.Add(readFixture(f, "../../testdata/resources/vertical/vertcff.otf"), uint8(0), uint8(DesubroutinizeCFF|DropLayout), []byte{0, 4, 1}, float32(0))
	f.Add(readFixture(f, "testdata/flex.ttf"), uint8(0), uint8(DropLayout|instanceFlag), []byte{5, 9}, float32(700))
	f.Add([]byte("bad"), uint8(1), uint8(0xff), []byte{0}, float32(1))
	f.Fuzz(func(t *testing.T, data []byte, index, flags uint8, picks []byte, axis float32) {
		if len(data) > 4<<20 || len(picks) > 1024 {
			t.Skip()
		}
		face, err := NewFace(data, uint32(index%4))
		if err != nil {
			return
		}
		defer face.Close()
		n := face.GlyphCount()
		if n == 0 {
			return
		}
		// Each pair of bytes picks a glyph; duplicates are left out, as
		// the subsetter rejects them.
		var glyphs []uint32
		seen := map[uint32]bool{}
		for i := 0; i+1 < len(picks); i += 2 {
			g := uint32(binary.BigEndian.Uint16(picks[i:])) % n
			if !seen[g] {
				seen[g] = true
				glyphs = append(glyphs, g)
			}
		}
		const valid = KeepHinting | DropLayout | RetainGIDs | DesubroutinizeCFF | KeepNotdefOutline
		sf := SubsetFlags(flags) & valid
		var sub *Subset
		if flags&instanceFlag != 0 {
			sub, err = NewSubsetInstance(face, glyphs, sf, []AxisValue{
				{Tag: Tag("wght"), Value: axis},
				{Tag: Tag("wdth"), Value: axis},
			})
		} else {
			sub, err = NewSubset(face, glyphs, sf)
		}
		if err != nil {
			return
		}
		defer sub.Close()
		out, err := sub.Bytes()
		if err != nil {
			return
		}
		if len(out) > maxSubsetGrowth*len(data)+1<<20 {
			t.Fatalf("subset of %d glyphs is %d bytes, from a %d-byte font", len(glyphs), len(out), len(data))
		}
		// The subset is read again when the PDF is written.
		if again, err := NewFace(out, 0); err == nil {
			again.Close()
		}
	})
}

// instanceFlag, in the flags byte of FuzzSubset, instances the subset at
// the axis value given.
const instanceFlag = 0x80
