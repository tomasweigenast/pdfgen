package fonts

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"
	"time"
)

// compositeFont returns a TrueType font whose glyph i is a composite of the
// glyphs listed in glyphs[i], or empty when the list is nil.
func compositeFont(glyphs [][]uint16) []byte {
	var glyf, loca []byte
	for _, components := range glyphs {
		loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
		if components == nil {
			continue
		}
		glyf = append(glyf, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0)
		for i, g := range components {
			flags := uint16(0)
			if i < len(components)-1 {
				flags = compMore
			}
			glyf = binary.BigEndian.AppendUint16(glyf, flags)
			glyf = binary.BigEndian.AppendUint16(glyf, g)
			glyf = append(glyf, 0, 0)
		}
	}
	loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
	n := len(glyphs)
	head := make([]byte, 54)
	binary.BigEndian.PutUint32(head, 0x00010000)
	binary.BigEndian.PutUint32(head[12:], 0x5F0F3CF5)
	binary.BigEndian.PutUint16(head[18:], 1000)
	binary.BigEndian.PutUint16(head[50:], 1) // long loca
	hhea := make([]byte, 36)
	binary.BigEndian.PutUint32(hhea, 0x00010000)
	binary.BigEndian.PutUint16(hhea[34:], uint16(n))
	maxp := make([]byte, 32)
	binary.BigEndian.PutUint32(maxp, 0x00010000)
	binary.BigEndian.PutUint16(maxp[4:], uint16(n))
	post := make([]byte, 32)
	binary.BigEndian.PutUint32(post, 0x00030000)
	cmap := []byte{
		0, 0, 0, 1, 0, 3, 0, 1, 0, 0, 0, 12, // one subtable, platform 3, encoding 1
		0, 4, 0, 32, 0, 0, 0, 4, 0, 4, 0, 1, 0, 0, // format 4, two segments
		0, 'A', 0xff, 0xff, 0, 0, // end codes, pad
		0, 'A', 0xff, 0xff, // start codes
		0xff, 0xc0, 0, 1, // deltas: A → glyph 1
		0, 0, 0, 0, // range offsets
	}
	tables := map[string][]byte{
		"cmap": cmap, "glyf": glyf, "head": head, "hhea": hhea, "hmtx": make([]byte, 4*n),
		"loca": loca, "maxp": maxp, "name": {0, 0, 0, 0, 0, 6}, "post": post,
	}
	tags := make([]string, 0, len(tables))
	for tag := range tables {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	out := binary.BigEndian.AppendUint32(nil, 0x00010000)
	out = binary.BigEndian.AppendUint16(out, uint16(len(tags)))
	out = append(out, 0, 0, 0, 0, 0, 0)
	offset := 12 + 16*len(tags)
	var data []byte
	for _, tag := range tags {
		table := tables[tag]
		out = append(out, tag...)
		out = binary.BigEndian.AppendUint32(out, 0)
		out = binary.BigEndian.AppendUint32(out, uint32(offset+len(data)))
		out = binary.BigEndian.AppendUint32(out, uint32(len(table)))
		data = append(data, table...)
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
	}
	return append(out, data...)
}

// chain returns the glyphs of a font where each of levels composites uses
// the next one width times.
func chain(levels, width int) [][]uint16 {
	glyphs := [][]uint16{nil}
	for g := 1; g < levels; g++ {
		glyphs = append(glyphs, slices.Repeat([]uint16{uint16(g + 1)}, width))
	}
	return append(glyphs, nil)
}

// addFont registers data as the only source of an @font-face rule.
func addFont(t *testing.T, data []byte) error {
	t.Helper()
	fc := newTestConfiguration(t)
	rule := FontFaceRule{Family: "composites", Src: []Source{{Value: "composites.ttf"}}}
	return fc.AddFontFace(rule, func(string) ([]byte, error) { return data, nil })
}

// Composites nested eight levels deep, each using the next level 32 times,
// make 2^35 component references from a font of two kilobytes. Subsetting
// refuses such a font, and viewers given the whole font follow its
// composites without end, so the font is not used.
func TestFontWithExplodingCompositesIsRefused(t *testing.T) {
	start := time.Now()
	if err := addFont(t, compositeFont(chain(8, 32))); !errors.Is(err, ErrFontFaceUnavailable) {
		t.Errorf("AddFontFace: %v, want the font refused", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("checking the font took %v", elapsed)
	}
}

func TestFontWithCompositeCycleIsRefused(t *testing.T) {
	for name, glyphs := range map[string][][]uint16{
		"itself":   {nil, {1}},
		"indirect": {nil, {2}, {3, 4}, {1}, nil},
	} {
		if err := addFont(t, compositeFont(glyphs)); !errors.Is(err, ErrFontFaceUnavailable) {
			t.Errorf("%s: AddFontFace: %v, want the font refused", name, err)
		}
	}
}

func TestFontWithSharedComponentsLoads(t *testing.T) {
	// Glyph 1 uses glyph 2 twice and glyph 3 once; glyph 3 uses glyph 2. A
	// chain of four levels of four references stays far under the bound.
	for name, glyphs := range map[string][][]uint16{
		"shared": {nil, {2, 3, 2}, nil, {2}},
		"chain":  chain(4, 4),
	} {
		if err := addFont(t, compositeFont(glyphs)); err != nil {
			t.Errorf("%s: AddFontFace: %v", name, err)
		}
	}
}

func TestCheckCompositesBoundsTheWork(t *testing.T) {
	face, err := NewFace(compositeFont(chain(8, 32)), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkComposites(face.loader); !errors.Is(err, errComposites) {
		t.Errorf("checkComposites: %v, want an error about composite glyphs", err)
	}
}
