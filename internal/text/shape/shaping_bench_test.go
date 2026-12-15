package shape

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// The benchmarks below shape the same corpus with every shaper in isolation,
// without the cache, the guard or any layout around them, so that the
// numbers of GoText and HarfBuzz compare the shaping engines alone. Run them
// with a cgo build, which HarfBuzz needs:
//
//	go test ./internal/text/shape -run '^$' -bench 'BenchmarkShape(Word|Paragraph|Batch|Arabic|Devanagari|CJK)$' -count=10 -benchmem

const (
	benchWord = "typography"

	benchArabicText = "السلام عليكم ورحمة الله وبركاته، مرحبا بالعالم. " +
		"بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ ١٢٣ وكتب الكاتب كتابا"
	// benchDevanagariText uses only what deva.ttf, a small subset, maps:
	// conjuncts with the virama, vowel signs and the letters they need.
	benchDevanagariText = "हिन्दी क्षत द्ध ज्ञ त्र ह्म दिन तुम वह यह नमसे कषाय शिव सुन धन " +
		"हिन्दी क्षत द्ध ज्ञ त्र ह्म दिन तुम वह यह नमसे कषाय शिव सुन धन"
)

// benchShape runs one benchmark per shaper that shapes the runs, one run
// after the other.
func benchShape(b *testing.B, runs []Run) {
	bytes := 0
	for _, r := range runs {
		bytes += len(string(r.Text[r.Start:r.End]))
	}
	for _, c := range testShapers {
		b.Run(c.name, func(b *testing.B) {
			skipUnavailable(b, c.shaper)
			b.ReportAllocs()
			b.SetBytes(int64(bytes))
			for b.Loop() {
				for _, r := range runs {
					c.shaper.Shape(r)
				}
			}
		})
	}
}

// scriptRun returns a run of text of face, repeated so that it is about the
// length of a paragraph.
func scriptRun(face *fonts.Face, text string, lang string, script language.Script, rtl bool) Run {
	runes := []rune(strings.Repeat(text+" ", 3))
	return Run{Text: runes, End: len(runes), Face: face, Size: 16, Lang: language.NewLanguage(lang), Script: script, RTL: rtl}
}

func BenchmarkShapeWord(b *testing.B) {
	face := loadFace(b, hbTestdata(b, "dejavu.ttf"))
	text := []rune(benchWord)
	benchShape(b, []Run{{Text: text, End: len(text), Face: face, Size: 16}})
}

func BenchmarkShapeParagraph(b *testing.B) {
	paragraph, _ := benchRuns(b)
	benchShape(b, []Run{paragraph})
}

// BenchmarkShapeBatch shapes the words of a paragraph as the line breaker
// does: in one batch where the shaper can, and one by one where not.
func BenchmarkShapeBatch(b *testing.B) {
	_, words := benchRuns(b)
	bytes := len(benchParagraph)
	for _, c := range testShapers {
		b.Run(c.name, func(b *testing.B) {
			skipUnavailable(b, c.shaper)
			b.ReportAllocs()
			b.SetBytes(int64(bytes))
			out := make([][]Glyph, len(words))
			for b.Loop() {
				ShapeBatch(c.shaper, words, out)
			}
		})
	}
}

func BenchmarkShapeArabic(b *testing.B) {
	face := loadFace(b, hbTestdata(b, "arabic.ttf"))
	benchShape(b, []Run{scriptRun(face, benchArabicText, "ar", language.Arabic, true)})
}

func BenchmarkShapeDevanagari(b *testing.B) {
	face := loadFace(b, hbTestdata(b, "deva.ttf"))
	run := scriptRun(face, benchDevanagariText, "hi", language.Devanagari, false)
	for i, r := range run.Text {
		if !face.HasGlyph(r) {
			b.Fatalf("the Devanagari font has no glyph for %q at %d", r, i)
		}
	}
	for _, g := range (GoText{}).Shape(run) {
		if g.Missing() {
			b.Fatalf("the Devanagari corpus has a missing glyph at cluster %d", g.Cluster)
		}
	}
	benchShape(b, []Run{run})
}

// BenchmarkShapeCJK shapes the characters the Japanese test font has: it is a
// small subset, so the text is made of the characters it maps rather than of
// a sentence, which would mostly shape as missing glyphs.
func BenchmarkShapeCJK(b *testing.B) {
	face := loadFace(b, hbTestdata(b, "hanjp.otf"))
	var mapped []rune
	for r := rune(0x3000); r <= 0xFFFF; r++ {
		if face.HasGlyph(r) {
			mapped = append(mapped, r)
		}
	}
	if len(mapped) < 10 {
		b.Fatalf("the CJK font maps only %d characters", len(mapped))
	}
	// Cycle through them to the length of a paragraph.
	var text []rune
	for i := 0; len(text) < 100; i++ {
		text = append(text, mapped[i%len(mapped)])
	}
	run := Run{Text: text, End: len(text), Face: face, Size: 16, Lang: language.NewLanguage("ja"), Script: language.Han}
	for _, g := range (GoText{}).Shape(run) {
		if g.Missing() {
			b.Fatalf("the CJK corpus has a missing glyph at cluster %d", g.Cluster)
		}
	}
	benchShape(b, []Run{run})
}
