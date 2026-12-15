package fonts

import (
	"encoding/binary"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
)

// glyfFont builds a minimal TrueType font whose glyphs are the given 'glyf'
// records, using a long 'loca' table.
func glyfFont(glyphs [][]byte) []byte {
	var glyf, loca []byte
	for _, g := range glyphs {
		loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
		glyf = append(glyf, g...)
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
		0, 0, 0, 1, 0, 3, 0, 1, 0, 0, 0, 12,
		0, 4, 0, 32, 0, 0, 0, 4, 0, 4, 0, 1, 0, 0,
		0, 'A', 0xff, 0xff, 0, 0,
		0, 'A', 0xff, 0xff,
		0xff, 0xc0, 0, 1,
		0, 0, 0, 0,
	}

	recs := []struct {
		tag   string
		bytes []byte
	}{
		{"cmap", cmap},
		{"glyf", glyf},
		{"head", head},
		{"hhea", hhea},
		{"hmtx", make([]byte, 4*n)},
		{"loca", loca},
		{"maxp", maxp},
		{"name", []byte{0, 0, 0, 0, 0, 6}},
		{"post", post},
	}
	out := binary.BigEndian.AppendUint32(nil, 0x00010000)
	out = binary.BigEndian.AppendUint16(out, uint16(len(recs)))
	out = append(out, 0, 0, 0, 0, 0, 0)
	offset := 12 + 16*len(recs)
	var data []byte
	for _, rec := range recs {
		out = append(out, rec.tag...)
		out = binary.BigEndian.AppendUint32(out, 0)
		out = binary.BigEndian.AppendUint32(out, uint32(offset+len(data)))
		out = binary.BigEndian.AppendUint32(out, uint32(len(rec.bytes)))
		data = append(data, rec.bytes...)
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
	}
	return append(out, data...)
}

// compositeRecord returns the 'glyf' record of a composite glyph built from the
// given component records.
func compositeRecord(components ...[]byte) []byte {
	glyph := []byte{0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0} // numberOfContours = -1
	for _, c := range components {
		glyph = append(glyph, c...)
	}
	return glyph
}

// component returns a composite component record: flags, glyph index, then the
// caller-supplied bytes (arguments, transformation and instructions).
func component(flags, index uint16, body ...byte) []byte {
	rec := binary.BigEndian.AppendUint16(nil, flags)
	rec = binary.BigEndian.AppendUint16(rec, index)
	return append(rec, body...)
}

// triangle is the 'glyf' record of a simple glyph with one contour of three
// on-curve points.
var triangle = []byte{
	0, 1, 0, 0, 0, 0, 0, 100, 0, 100, // contours, bounding box
	0, 2, // end point of the contour
	0, 0, // no instructions
	1, 1, 1, // on-curve points, word coordinates
	0, 0, 0, 100, 0xff, 0xce, // x deltas: 0, 100, -50
	0, 0, 0, 0, 0, 100, // y deltas: 0, 0, 100
}

// The lazy table must accept and reject composite glyphs exactly like the eager
// parser, including the component transformation and instruction layouts. A
// rejected glyph is drawn empty, and the other glyphs keep their outlines.
func TestGlyfCompositeFlagsMatchEagerParse(t *testing.T) {
	cases := []struct {
		name  string
		valid bool
		glyph []byte
	}{
		{"plain", true, compositeRecord(component(0, 1, 0, 0))},
		{"words", true, compositeRecord(component(0x0001, 1, 0, 0, 0, 0))},
		{"scale", true, compositeRecord(component(0x0008, 1, 0, 0, 0x40, 0x00))},
		{"xyscale", true, compositeRecord(component(0x0040, 1, 0, 0, 0x40, 0, 0x40, 0))},
		{"twobytwo", true, compositeRecord(component(0x0080, 1, 0, 0, 0x40, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x40))},
		{"instructions", true, compositeRecord(component(0x0100, 1, 0, 0, 0, 2, 0xaa, 0xbb))},
		{"scale and instructions", true, compositeRecord(component(0x0108, 1, 0, 0, 0x40, 0x00, 0, 2, 0xaa, 0xbb))},
		{"two components", true, compositeRecord(
			component(0x0020, 1, 0, 0),
			component(0x0040, 1, 0, 0, 0x40, 0, 0x40, 0),
		)},
		{"truncated scale", false, compositeRecord(component(0x0008, 1, 0, 0))},
		{"truncated xyscale", false, compositeRecord(component(0x0040, 1, 0, 0, 0x40, 0))},
		{"truncated instructions", false, compositeRecord(component(0x0100, 1, 0, 0, 0, 9, 0xaa))},
		{"truncated second component", false, compositeRecord(
			component(0x0020, 1, 0, 0),
			component(0x0040, 1, 0, 0, 0x40),
		)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			face, err := NewFace(glyfFont([][]byte{nil, triangle, tc.glyph}), 0)
			if err != nil {
				t.Fatalf("NewFace: %v", err)
			}
			if got := glyfAccepted(t, face); got != tc.valid {
				t.Fatalf("eager parser accepts the table: %v, want %v", got, tc.valid)
			}
			for gid, want := range []bool{false, true, tc.valid} {
				outline, ok := face.GoText.GlyphDataOutline(font.GID(gid))
				if !ok {
					t.Fatalf("glyph %d has no outline", gid)
				}
				if got := len(outline.Segments) > 0; got != want {
					t.Errorf("glyph %d: drawn: %v, want %v", gid, got, want)
				}
			}
		})
	}
}
