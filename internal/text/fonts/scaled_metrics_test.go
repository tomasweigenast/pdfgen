package fonts

import (
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
	"github.com/tomasweigenast/pdfgen/internal/gotext/harfbuzz"
)

// Advances are whole font units, and the fixed-point multiplier used to scale
// them truncates before the product is rounded, so a scale that is not a
// multiple of the upem gives the whole font unit of the product, not the
// rounded exact ratio. The caps font has an upem of 1000 and advances of 500.
func TestAdvancesScaleFromWholeFontUnits(t *testing.T) {
	face, err := NewFace(readResource(t, "caps/testcaps.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	gid, ok := face.GoText.NominalGlyph('P')
	if !ok {
		t.Fatal("the caps font has no P")
	}
	if adv := face.GoText.HorizontalAdvance(gid); adv != 500 {
		t.Fatalf("advance = %g, want 500 font units", adv)
	}
	for _, tc := range []struct {
		scale int32
		want  harfbuzz.Position
	}{
		{1000, 500},
		{1536, 768},
		{333, 166},
		{777, 388},
		{1613, 806},
	} {
		h := harfbuzz.NewFont(face.GoText)
		h.XScale = tc.scale
		if got := h.GlyphHAdvance(gid); got != tc.want {
			t.Errorf("advance at scale %d = %d, want %d", tc.scale, got, tc.want)
		}
	}
}

// Shaped positions use the same fixed-point scaling, so a text of two 500-unit
// advances is 2*166, not 2*167, at a scale of 333.
func TestShapedPositionsUseFixedPointScaling(t *testing.T) {
	face, err := NewFace(readResource(t, "caps/testcaps.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	h := harfbuzz.NewFont(face.GoText)
	h.XScale, h.YScale = 333, 333
	buf := harfbuzz.NewBuffer()
	buf.AddRunes([]rune("Pp"), 0, 2)
	buf.GuessSegmentProperties()
	buf.Shape(h, nil)
	if len(buf.Pos) != 2 {
		t.Fatalf("shaped %d glyphs, want 2", len(buf.Pos))
	}
	for i, pos := range buf.Pos {
		if pos.XAdvance != 166 {
			t.Errorf("glyph %d advance = %d, want 166", i, pos.XAdvance)
		}
	}
}

// Scaled extents cover both corners of the glyph: the origin is floored and
// the far corner ceiled, rather than rounding each distance on its own.
func TestGlyphExtentsCoverScaledCorners(t *testing.T) {
	face, err := NewFace(readResource(t, "caps/testcaps.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	gid, ok := face.GoText.NominalGlyph('P')
	if !ok {
		t.Fatal("the caps font has no P")
	}
	// The box of P is (100, 0)-(400, 800) font units at an upem of 1000.
	for _, tc := range []struct {
		scale int32
		want  harfbuzz.GlyphExtents
	}{
		{1000, harfbuzz.GlyphExtents{XBearing: 100, YBearing: 800, Width: 300, Height: -800}},
		{1536, harfbuzz.GlyphExtents{XBearing: 153, YBearing: 1228, Width: 462, Height: -1228}},
		{333, harfbuzz.GlyphExtents{XBearing: 33, YBearing: 266, Width: 101, Height: -266}},
	} {
		h := harfbuzz.NewFont(face.GoText)
		h.XScale, h.YScale = tc.scale, tc.scale
		got, ok := h.GlyphExtents(gid)
		if !ok {
			t.Fatalf("no extents at scale %d", tc.scale)
		}
		if got != tc.want {
			t.Errorf("extents at scale %d = %+v, want %+v", tc.scale, got, tc.want)
		}
	}
}

// A design coordinate that is not a whole weight still gives whole advances:
// the variation delta is rounded like the outline bounds it comes from.
func TestVariableInstanceAdvancesAreWholeFontUnits(t *testing.T) {
	face, err := NewFace(mustRead(t, "var-slnt.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	inst := face.Instance([]font.Variation{{Tag: wghtTag, Value: 433}})
	gid, ok := inst.GoText.NominalGlyph('A')
	if !ok {
		t.Fatal("the variable font has no A")
	}
	// 600 units plus the rounded 11% of the 60-unit bold delta.
	if adv := inst.GoText.HorizontalAdvance(gid); adv != 607 {
		t.Errorf("advance = %g, want 607 font units", adv)
	}
	for gid := font.GID(0); gid < 6; gid++ {
		ext, ok := inst.GoText.GlyphExtents(gid)
		if !ok {
			t.Fatalf("glyph %d has no extents", gid)
		}
		for _, v := range []float32{ext.XBearing, ext.YBearing, ext.Width, ext.Height} {
			if float32(int32(v)) != v {
				t.Errorf("glyph %d extents %+v are not whole font units", gid, ext)
				break
			}
		}
	}
}

// The design coordinates of a variable face are normalized in 16.16 fixed
// point, mapped by avar in that precision and only then rounded to 2.14, as
// the shaper does; the two implementations in the tree must agree.
func TestNormalizeVariationsMatchesFixedPointPipeline(t *testing.T) {
	face, err := NewFace(mustRead(t, "var-slnt.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	axes := face.Axes()
	if len(axes) != 2 || axes[0].Tag != wghtTag || axes[1].Tag != slntTag {
		t.Fatalf("axes = %v, want wght then slnt", axes)
	}
	vars := []font.Variation{{Tag: wghtTag, Value: 404}, {Tag: slntTag, Value: -10.8}}
	design := []float32{404, -10.8}
	if got, want := face.GoText.NormalizeVariations(design), []font.VarCoord{219, -14745}; !slices.Equal(got, want) {
		t.Errorf("normalized = %v, want %v", got, want)
	}
	if got, want := normalizedCoords(axes, face.avar, vars), face.GoText.NormalizeVariations(design); !slices.Equal(got, want) {
		t.Errorf("normalizedCoords = %v, NormalizeVariations = %v", got, want)
	}
}

// MapFloat maps unrounded normalized coordinates, interpolating between the
// avar points and keeping the duplicate and out-of-range recovery rules.
func TestSegmentMapsMapFloat(t *testing.T) {
	sm := tables.SegmentMaps{AxisValueMaps: []tables.AxisValueMap{
		{FromCoordinate: -1 << 14, ToCoordinate: -1 << 14},
		{FromCoordinate: 0, ToCoordinate: 0},
		{FromCoordinate: 1 << 13, ToCoordinate: 1 << 12},
		{FromCoordinate: 1 << 14, ToCoordinate: 1 << 14},
	}}
	for _, tc := range []struct{ value, want float32 }{
		{-1, -1}, {-0.5, -0.5}, {0, 0}, {0.25, 0.125}, {0.5, 0.25}, {0.75, 0.625}, {1, 1},
	} {
		if got := sm.MapFloat(tc.value); got != tc.want {
			t.Errorf("MapFloat(%g) = %g, want %g", tc.value, got, tc.want)
		}
	}
	if got := (tables.SegmentMaps{}).MapFloat(0.3); got != 0.3 {
		t.Errorf("MapFloat without points = %g, want 0.3", got)
	}
	one := tables.SegmentMaps{AxisValueMaps: []tables.AxisValueMap{
		{FromCoordinate: 0, ToCoordinate: 1 << 13},
	}}
	if got := one.MapFloat(0.25); got != 0.75 {
		t.Errorf("MapFloat with one point = %g, want 0.75", got)
	}
}
