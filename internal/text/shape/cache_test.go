package shape

import (
	"maps"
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

type batchCounter struct {
	shaper           Shaper
	singles, batches int
}

func (s *batchCounter) Shape(r Run) []Glyph {
	s.singles++
	return s.shaper.Shape(r)
}

func (s *batchCounter) ShapeBatch(runs []Run, out [][]Glyph) {
	s.batches++
	ShapeBatch(s.shaper, runs, out)
}

func TestCacheBatchesColdRunsAndReusesThem(t *testing.T) {
	face := testFace(t)
	text := []rune("abcd")
	runs := make([]Run, len(text))
	for i := range runs {
		runs[i] = Run{Text: text, Start: i, End: i + 1, Face: face, Size: 16}
	}
	inner := &batchCounter{shaper: GoText{}}
	cache := NewCache(Guard(inner))
	out := make([][]Glyph, len(runs))
	for range 2 {
		ShapeBatch(cache, runs, out)
		for i, r := range runs {
			want := inner.shaper.Shape(r)
			if !slices.Equal(out[i], want) {
				t.Fatalf("run %d: got %v, want %v", i, out[i], want)
			}
		}
	}
	if inner.batches != 1 || inner.singles != 0 {
		t.Errorf("cold and warm calls made %d batches and %d singles, want one batch", inner.batches, inner.singles)
	}
}

func BenchmarkColdShapeCacheBatch(b *testing.B) {
	_, runs := benchRuns(b)
	for _, shaper := range testShapers {
		b.Run(shaper.name, func(b *testing.B) {
			skipUnavailable(b, shaper.shaper)
			cache := NewCache(Guard(shaper.shaper))
			out := make([][]Glyph, len(runs))
			b.ReportAllocs()
			for b.Loop() {
				clear(cache.runs)
				cache.runes = 0
				ShapeBatch(cache, runs, out)
			}
		})
	}
}

func TestCacheBatchKeepsSequentialEviction(t *testing.T) {
	face := testFace(t)
	text := []rune("abcd")
	a := Run{Text: text, End: 1, Face: face, Size: 16}
	b, d := a, a
	b.Start, b.End = 1, 2
	d.Start, d.End = 3, 4
	runs := []Run{a, a, b, d, b, d}
	inner := &batchCounter{shaper: GoText{}}
	got, want := NewCache(Guard(inner)), NewCache(GoText{})
	got.limit, want.limit = 2, 2
	out := make([][]Glyph, len(runs))
	ShapeBatch(got, runs, out)
	for i, r := range runs {
		if expected := want.Shape(r); !slices.Equal(out[i], expected) {
			t.Fatalf("run %d: got %v, want %v", i, out[i], expected)
		}
	}
	if !maps.EqualFunc(got.runs, want.runs, slices.Equal[[]Glyph]) || got.runes != want.runes {
		t.Errorf("batch and individual runs left different cache contents")
	}
}
