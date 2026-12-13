package fonts

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
)

// Glyphs of the vertical test fonts (testdata/resources/vertical): あ is a
// box from -70 to 730 units with a top side bearing of 150, and the vertical
// form of 、 has a VORG entry of 930 in vertcff.otf.
const (
	vertGIDHiraganaA = 5
	vertGIDCommaVert = 12
)

func verticalTestFace(t testing.TB, name string) *Face {
	t.Helper()
	f, err := NewFace(readResource(t, "vertical/"+name), 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestVerticalOrigin(t *testing.T) {
	for _, c := range []struct {
		name string
		font string
		gid  uint16
		x, y float32
	}{
		{"TrueType: top phantom point", "verttt.ttf", vertGIDHiraganaA, 500, 880},
		{"CFF: VORG entry", "vertcff.otf", vertGIDCommaVert, 500, 930},
		{"CFF: VORG default", "vertcff.otf", vertGIDHiraganaA, 500, 880},
		{"no vertical metrics: ascender", "novert.ttf", vertGIDHiraganaA, 500, 880},
		{"TrueType with VORG: VORG ignored", "vorgtt.ttf", vertGIDHiraganaA, 500, 880},
	} {
		x, y := verticalTestFace(t, c.font).VerticalOrigin(c.gid)
		if x != c.x || y != c.y {
			t.Errorf("%s: origin = (%v, %v), want (%v, %v)", c.name, x, y, c.x, c.y)
		}
	}
}

// The shaper reads VORG whatever the outlines, as HarfBuzz does, and centers
// glyphs by their extents without vertical metrics: VerticalOrigin is what
// keeps TrueType fonts from VORG and baselines aligned.
func TestShaperOriginDiffersFromVerticalOrigin(t *testing.T) {
	if _, y := verticalTestFace(t, "vorgtt.ttf").GoText.GlyphVOrigin(font.GID(vertGIDHiraganaA)); y != 300 {
		t.Errorf("shaper origin with VORG in a TrueType font = %v, want the VORG default 300", y)
	}
	if _, y := verticalTestFace(t, "novert.ttf").GoText.GlyphVOrigin(font.GID(vertGIDHiraganaA)); y == 880 {
		t.Error("shaper origin without vertical metrics is the ascender; VerticalOrigin no longer needs its fallback")
	}
}

// A TrueType font with VORG falls back to the ascender for a glyph it does
// not have.
func TestVerticalOriginUnknownGlyph(t *testing.T) {
	if _, y := verticalTestFace(t, "vorgtt.ttf").VerticalOrigin(1000); y != 880 {
		t.Errorf("origin of a glyph the font does not have = %v, want the ascender 880", y)
	}
}
