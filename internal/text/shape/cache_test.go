package shape

import (
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

func cacheRuns(t *testing.T) []Run {
	faces := []*fonts.Face{testFace(t)}
	arabic := []rune("ـمرحبا بالعالم مـ")
	if f := systemFace(t,
		"/usr/share/fonts/truetype/noto/NotoSansArabic-Regular.ttf",
		"/usr/share/fonts/noto/NotoSansArabic-Regular.ttf",
		"/System/Library/Fonts/Supplemental/Arial.ttf",
		"/Library/Fonts/Arial Unicode.ttf",
	); f.HasGlyph('م') {
		faces = append(faces, f)
	}
	latin := []rune("office affine shuffle AV To")
	var runs []Run
	for _, face := range faces {
		for _, text := range [][]rune{latin, arabic} {
			for start := 0; start < len(text); start += 3 {
				for _, end := range []int{start + 1, start + 2, start + 5, len(text)} {
					end = min(end, len(text))
					base := Run{Text: text, Start: start, End: end, Face: face, Size: 16}
					runs = append(runs, base)
					v := base
					v.Hyphen = true
					runs = append(runs, v)
					v = base
					v.RTL, v.Script, v.Lang = true, language.Arabic, language.NewLanguage("ar")
					runs = append(runs, v)
					v = base
					v.Size = 9.5
					v.Features = []fonts.Feature{{Tag: "liga"}, {Tag: "kern"}}
					runs = append(runs, v)
					v = base
					v.Features = []fonts.Feature{{Tag: "liga", Value: 1}}
					runs = append(runs, v)
					v = base
					v.Lang = language.NewLanguage("tr")
					runs = append(runs, v)
				}
			}
		}
	}
	// One letter, joined to letters on both sides, to one side or to none.
	for _, face := range faces[1:] {
		for _, text := range []string{"ببب", " بب", "بب ", " ب "} {
			runs = append(runs, Run{Text: []rune(text), Start: 1, End: 2, Face: face, Size: 16,
				RTL: true, Script: language.Arabic})
		}
	}
	return runs
}

func TestCacheShapesLikeItsShaper(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		runs := cacheRuns(t)
		for _, limit := range []int{1 << 20, 40} {
			c := NewCache(s)
			c.limit = limit
			for round := range 2 {
				for i, r := range runs {
					// The same text in a new slice gives the same glyphs.
					r.Text = slices.Clone(r.Text)
					if got, want := c.Shape(r), s.Shape(r); !slices.Equal(got, want) {
						t.Fatalf("limit %d, round %d, run %d (%d:%d %+v): got %v, want %v",
							limit, round, i, r.Start, r.End, r, got, want)
					}
				}
			}
		}
	})
}

func TestCacheKeepsItsSize(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		c := NewCache(s)
		c.limit = 40
		for _, r := range cacheRuns(t) {
			c.Shape(r)
			if c.runes > c.limit {
				t.Fatalf("%d characters kept, limit %d", c.runes, c.limit)
			}
		}
	})
}

func TestCacheTellsInvalidCharactersApart(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		c := NewCache(s)
		face := testFace(t)
		for _, text := range [][]rune{{'a', 0xd800, 'b'}, {'a', 0x110000, 'b'}, {'a', 0xfffd, 'b'}} {
			c.Shape(Run{Text: text, End: len(text), Face: face, Size: 16})
		}
		if len(c.runs) != 3 {
			t.Errorf("%d runs kept for 3 texts", len(c.runs))
		}
	})
}
