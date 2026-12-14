package shape

import (
	"slices"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// The vertical test fonts (testdata/resources/vertical) have 1000 units per
// em. Their glyphs are, in order: .notdef, space, A, B, C, あ, 漢, 、, 。, 「,
// 」, ー, the vertical forms of 、。「」ー and, in vertcff.otf only, the
// rotated forms of space, A and B.
const (
	gidA         = 2
	gidHiraganaA = 5
	gidComma     = 7
	gidCommaVert = 12
	gidBarVert   = 16
	gidSpaceVrt2 = 17
	gidAVrt2     = 18
	gidBVrt2     = 19
)

func verticalFace(t testing.TB, name string) *fonts.Face {
	t.Helper()
	return loadFace(t, testutil.ResourcePath(t, "vertical/"+name))
}

func shapeUpright(s Shaper, f *fonts.Face, size float64, text string, features ...fonts.Feature) []Glyph {
	runes := []rune(text)
	return s.Shape(Run{Text: runes, End: len(runes), Face: f, Size: size, Features: features, Orientation: Upright})
}

func ids(glyphs []Glyph) []uint32 {
	out := make([]uint32, len(glyphs))
	for i, g := range glyphs {
		out[i] = g.ID
	}
	return out
}

func TestVerticalOrientationValues(t *testing.T) {
	for _, c := range []struct {
		r    rune
		want verticalOrientation
	}{
		{'A', voR}, {' ', voR}, {'1', voR}, {'́', voR}, {'§', voU},
		{'あ', voU}, {'漢', voU}, {'\U00020000', voU}, {'\U0001F600', voU},
		{'、', voTu}, {'。', voTu}, {'！', voTu},
		{'「', voTr}, {'」', voTr}, {'ー', voTr}, {'～', voTr},
	} {
		if got := lookupVerticalOrientation(c.r); got != c.want {
			t.Errorf("Vertical_Orientation of %U = %d, want %d", c.r, got, c.want)
		}
	}
}

// Upright glyphs come in the frame of the line: their advance is the
// vertical advance, along X, and their offsets are relative to the vertical
// origin, so that a font without positioning features gives none.
func TestShapeUprightGivesVerticalAdvances(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		for _, name := range []string{"verttt.ttf", "vertcff.otf", "vorgtt.ttf"} {
			face := verticalFace(t, name)
			glyphs := shapeUpright(s, face, 10, "あ、。「」ーA")
			want := []uint32{gidHiraganaA, gidCommaVert, gidCommaVert + 1, gidCommaVert + 2, gidCommaVert + 3, gidBarVert, gidA}
			if !slices.Equal(ids(glyphs), want) {
				t.Errorf("%s: glyphs = %v, want the vertical forms %v", name, ids(glyphs), want)
			}
			for i, g := range glyphs {
				wantAdvance := int32(10240)
				if g.ID == gidA {
					// The vertical advance of A, 800 units, not its width.
					wantAdvance = 8192
				}
				if g.XAdvance != wantAdvance || g.YAdvance != 0 || g.XOffset != 0 || g.YOffset != 0 {
					t.Errorf("%s: glyph %d = %+v, want an advance of %d and no offset", name, i, g, wantAdvance)
				}
			}
		}
	})
}

// Without vertical metrics, every glyph advances by the ascent plus the
// descent, and nothing substitutes vertical forms.
func TestShapeUprightWithoutVerticalMetrics(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := verticalFace(t, "novert.ttf")
		glyphs := shapeUpright(s, face, 10, "あ、A")
		if want := []uint32{gidHiraganaA, gidComma, gidA}; !slices.Equal(ids(glyphs), want) {
			t.Fatalf("glyphs = %v, want %v", ids(glyphs), want)
		}
		for i, g := range glyphs {
			if g.XAdvance != 10240 || g.XOffset != 0 || g.YOffset != 0 {
				t.Errorf("glyph %d = %+v, want an advance of one em and no offset", i, g)
			}
		}
	})
}

// Clusters index the shaped text in bytes, as for horizontal text.
func TestShapeUprightClusters(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		glyphs := shapeUpright(s, verticalFace(t, "verttt.ttf"), 10, "あ、A")
		var clusters []int
		for _, g := range glyphs {
			clusters = append(clusters, int(g.Cluster))
		}
		if want := []int{0, 3, 6}; !slices.Equal(clusters, want) {
			t.Errorf("clusters = %v, want %v", clusters, want)
		}
	})
}

// The cache keeps upright and horizontal shapings of the same text apart,
// and shares the horizontal ones with sideways runs.
func TestCacheKeepsOrientationsApart(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := verticalFace(t, "verttt.ttf")
		counter := &countingShaper{inner: s}
		c := NewCache(counter)
		text := []rune("、A")
		run := Run{Text: text, End: len(text), Face: face, Size: 10}
		horizontal := c.Shape(run)
		run.Orientation = Upright
		upright := c.Shape(run)
		run.Orientation = Sideways
		sideways := c.Shape(run)
		if counter.n != 2 {
			t.Errorf("shaped %d times, want 2", counter.n)
		}
		if horizontal[0].ID != gidComma || upright[0].ID != gidCommaVert {
			t.Errorf("glyphs = %v and %v, want the horizontal and the vertical comma", ids(horizontal), ids(upright))
		}
		if !slices.Equal(horizontal, sideways) {
			t.Errorf("sideways glyphs = %+v, want the horizontal ones %+v", sideways, horizontal)
		}
	})
}

type countingShaper struct {
	inner Shaper
	n     int
}

func (c *countingShaper) Shape(r Run) []Glyph {
	c.n++
	return c.inner.Shape(r)
}

func orient(s Shaper, face *fonts.Face, text string, upright bool) []Segment {
	runes := []rune(text)
	return Orient(s, Run{Text: runes, End: len(runes), Face: face, Size: 10}, upright)
}

func TestOrient(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		up := func(start, end int) Segment { return Segment{Start: start, End: end, Orientation: Upright} }
		side := func(start, end int) Segment { return Segment{Start: start, End: end, Orientation: Sideways} }
		rotated := func(start, end int) Segment {
			return Segment{Start: start, End: end, Orientation: Upright, Features: rotatedForms}
		}
		for _, c := range []struct {
			name, font, text string
			upright          bool
			want             []Segment
		}{
			// Japanese with its punctuation is upright, Latin is sideways.
			{"mixed", "verttt.ttf", "あ、。「」ーAB", false, []Segment{up(0, 6), side(6, 8)}},
			// Tr characters are upright only with a vertical form.
			{"no vertical forms", "novert.ttf", "あ、「」ー", false, []Segment{up(0, 2), side(2, 5)}},
			{"upright", "verttt.ttf", "あ「AB」", true, []Segment{up(0, 5)}},
			// A combining mark stays with its base.
			{"combining mark", "verttt.ttf", "Áあ", false, []Segment{side(0, 2), up(2, 3)}},
			// vrt2 gives rotated glyphs when it has them all...
			{"vrt2", "vertcff.otf", "あA Bあ", false, []Segment{up(0, 1), rotated(1, 4), up(4, 5)}},
			// ...and C has none.
			{"vrt2 missing a glyph", "vertcff.otf", "AC", false, []Segment{side(0, 2)}},
			// A font with vert only turns Latin.
			{"vert only", "verttt.ttf", "A B", false, []Segment{side(0, 3)}},
		} {
			got := orient(s, verticalFace(t, c.font), c.text, c.upright)
			if !slices.EqualFunc(got, c.want, func(a, b Segment) bool {
				return a.Start == b.Start && a.End == b.End && a.Orientation == b.Orientation && slices.Equal(a.Features, b.Features)
			}) {
				t.Errorf("%s: segments = %+v, want %+v", c.name, got, c.want)
			}
		}
	})
}

// A segment of rotated glyphs is shaped upright with vrt2 and without vert:
// it gets the rotated glyphs, which advance by their vertical advance, the
// width of the horizontal glyph.
func TestShapeRotatedGlyphs(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := verticalFace(t, "vertcff.otf")
		glyphs := shapeUpright(s, face, 10, "A B", rotatedForms...)
		if want := []uint32{gidAVrt2, gidSpaceVrt2, gidBVrt2}; !slices.Equal(ids(glyphs), want) {
			t.Fatalf("glyphs = %v, want %v", ids(glyphs), want)
		}
		if want := []int32{6144, 3072, 6144}; !slices.Equal(advances(glyphs), want) {
			t.Errorf("advances = %v, want %v", advances(glyphs), want)
		}
	})
}

func TestOrientEmptyRun(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		if got := Orient(s, Run{}, false); got != nil {
			t.Errorf("Orient of an empty run = %v, want nil", got)
		}
	})
}

// Probing the font for vertical and rotated forms costs one shaping of each
// distinct character and context through a cache, however long the text.
func TestOrientProbesAreBounded(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		for _, name := range []string{"novert.ttf", "vertcff.otf"} {
			face := verticalFace(t, name)
			counter := &countingShaper{inner: s}
			c := NewCache(counter)
			text := []rune(strings.Repeat("「A", 20000))
			segments := Orient(c, Run{Text: text, End: len(text), Face: face, Size: 10}, false)
			if len(segments) == 0 || segments[len(segments)-1].End != len(text) {
				t.Fatalf("%s: segments do not cover the text", name)
			}
			if counter.n > 20 {
				t.Errorf("%s: %d shapings for %d characters", name, counter.n, len(text))
			}
		}
	})
}
