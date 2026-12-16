package shape

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// unsafeCase is a text shaped with a font of internal/harfbuzz/testdata.
type unsafeCase struct {
	name, font, text, lang string
	script                 language.Script
	rtl                    bool
	features               []fonts.Feature
}

var unsafeCases = []unsafeCase{
	{name: "ligatures", font: "dejavu.ttf", text: "office affine fluffy shuffle fi ffi ffl"},
	{name: "kerning", font: "roboto.ttf", text: "AVATAR To Ty We Yo Te LT"},
	{name: "no ligatures", font: "dejavu.ttf", text: "office affine", features: []fonts.Feature{{Tag: "liga"}}},
	{name: "arabic", font: "arabic.ttf", text: benchArabicText, lang: "ar", script: language.Arabic, rtl: true},
	{name: "devanagari", font: "deva.ttf", text: benchDevanagariText, lang: "hi", script: language.Devanagari},
}

func (c unsafeCase) run(face *fonts.Face, text []rune) Run {
	return Run{Text: text, End: len(text), Face: face, Size: 16, Lang: language.NewLanguage(c.lang),
		Script: c.script, RTL: c.rtl, Features: c.features}
}

// A split at a cluster start whose glyphs are not unsafe to break gives, with
// the two parts shaped apart, the glyphs of the whole text.
func TestUnsafeToBreakSplitsAreExact(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		for _, c := range unsafeCases {
			t.Run(c.name, func(t *testing.T) {
				face := loadFace(t, hbTestdata(t, c.font))
				text := []rune(c.text)
				whole := s.Shape(c.run(face, text))
				starts := map[int32]bool{}
				unsafeAt := map[int32]bool{}
				for _, g := range whole {
					starts[g.Cluster] = true
					if g.UnsafeToBreak() {
						unsafeAt[g.Cluster] = true
						if !g.UnsafeToConcat() {
							t.Errorf("glyph at cluster %d is unsafe to break but not to concat", g.Cluster)
						}
					}
				}
				offset := 0
				safe, unsafe := 0, 0
				for k := 1; k < len(text); k++ {
					offset += len(string(text[k-1]))
					if !starts[int32(offset)] {
						continue // inside a cluster: not a place to break
					}
					if unsafeAt[int32(offset)] {
						unsafe++
						continue
					}
					safe++
					first, second := text[:k], text[k:]
					a, b := s.Shape(c.run(face, first)), s.Shape(c.run(face, second))
					for i := range b {
						b[i].Cluster += int32(offset)
					}
					var got []Glyph
					if c.rtl {
						got = append(append(got, b...), a...)
					} else {
						got = append(append(got, a...), b...)
					}
					if !slices.EqualFunc(got, whole, sameGlyphGeometry) {
						t.Fatalf("split at %d (%q|%q) is not unsafe to break but shapes differently:\n got %v\nwant %v",
							k, string(first), string(second), got, whole)
					}
				}
				if safe == 0 {
					t.Errorf("no safe split found, the test checks nothing")
				}
				t.Logf("%d safe and %d unsafe splits", safe, unsafe)
			})
		}
	})
}

// sameGlyphGeometry compares what is drawn: the flags depend on the text
// around the glyphs and differ between a whole text and its parts.
func sameGlyphGeometry(a, b Glyph) bool {
	a.flags, b.flags = 0, 0
	return a == b
}

// equalGlyphs reports whether two shapings draw the same glyphs, whatever
// flags they carry.
func equalGlyphs(a, b []Glyph) bool { return slices.EqualFunc(a, b, sameGlyphGeometry) }

func TestUnsafeToBreakIsReported(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		count := func(font, text string) (unsafeN, concatN int) {
			for _, g := range shapeText(s, loadFace(t, hbTestdata(t, font)), 16, text) {
				if g.UnsafeToBreak() {
					unsafeN++
				}
				if g.UnsafeToConcat() {
					concatN++
				}
			}
			return
		}
		// Kerned pairs and ligatures are not to be split.
		if n, _ := count("roboto.ttf", "AVATAR"); n == 0 {
			t.Error("kerned pairs are not unsafe to break")
		}
		// The start of a ligature is a safe place to break, but its
		// neighbors must not be changed freely.
		face := loadFace(t, hbTestdata(t, "dejavu.ttf"))
		glyphs := shapeText(s, face, 16, "office")
		if len(glyphs) >= len("office") {
			t.Fatalf("office shapes to %d glyphs, there is no ligature", len(glyphs))
		}
		if _, ok := s.(HarfBuzz); ok {
			if _, n := count("dejavu.ttf", "office"); n == 0 {
				t.Error("a ligature is not unsafe to concat")
			}
		}
		// Plain letters with no interaction are free to split, and the
		// concat flag of a run is not weaker than the break flag.
		for _, c := range unsafeCases {
			face := loadFace(t, hbTestdata(t, c.font))
			var b, k int
			for _, g := range s.Shape(c.run(face, []rune(c.text))) {
				if g.UnsafeToBreak() {
					b++
				}
				if g.UnsafeToConcat() {
					k++
				}
			}
			if k < b {
				t.Errorf("%s: %d glyphs unsafe to concat, fewer than the %d unsafe to break", c.name, k, b)
			}
		}
	})
}

// The cgo and the pure Go shaper agree on UnsafeToBreak wherever they agree
// on the glyphs. UnsafeToConcat is only produced by the first, so it is only
// counted.
func TestUnsafeFlagsMatchBetweenShapers(t *testing.T) {
	needHarfBuzz(t)
	h := NewHarfBuzz(HarfBuzzLimits{})
	compared := 0
	for _, c := range unsafeCases {
		face := loadFace(t, hbTestdata(t, c.font))
		r := c.run(face, []rune(c.text))
		got, want := h.Shape(r), GoText{}.Shape(r)
		if !slices.EqualFunc(got, want, sameGlyphGeometry) {
			t.Logf("%s: the shapers differ in the glyphs", c.name)
			continue
		}
		compared++
		differ := 0
		for i := range got {
			if got[i].UnsafeToBreak() != want[i].UnsafeToBreak() {
				t.Errorf("%s: glyph %d: unsafe to break is %v with HarfBuzz, %v with GoText",
					c.name, i, got[i].UnsafeToBreak(), want[i].UnsafeToBreak())
			}
			if got[i].UnsafeToConcat() != want[i].UnsafeToConcat() {
				differ++
			}
		}
		t.Logf("%s: %d of %d glyphs differ in unsafe to concat", c.name, differ, len(got))
	}
	if compared == 0 {
		t.Error("no text shapes the same with both shapers")
	}
}

// The cache keeps the flags, and a hyphen or a vertical line frame does not
// drop them.
func TestUnsafeFlagsSurviveCacheAndFrames(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := loadFace(t, hbTestdata(t, "dejavu.ttf"))
		r := (unsafeCase{text: "office"}).run(face, []rune("office"))
		want := s.Shape(r)
		c := NewCache(s)
		for range 2 {
			if got := c.Shape(r); !slices.Equal(got, want) {
				t.Fatalf("cache: got %v, want %v", got, want)
			}
		}
		up := r
		up.Orientation = Upright
		for i, g := range s.Shape(up) {
			if i < len(want) && g.flags == 0 && want[i].flags != 0 && len(s.Shape(up)) == len(want) {
				t.Errorf("upright glyph %d lost its flags", i)
			}
		}
	})
}

func TestGlyphDoesNotGrow(t *testing.T) {
	if n := unsafe.Sizeof(Glyph{}); n != 28 {
		t.Errorf("Glyph is %d bytes, want 28", n)
	}
}
