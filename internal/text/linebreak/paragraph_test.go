package linebreak

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// newShapingContext returns a context with fonts that kern, form
// ligatures and join: DejaVu Sans for Latin, then Arabic, Han and
// Devanagari fonts as fallbacks.
func newShapingContext(t testing.TB) *Context {
	t.Helper()
	fc := fonts.NewFontConfiguration(fonts.WithoutSystemFonts())
	dir := filepath.Join(testutil.ModuleRoot(t), "internal", "harfbuzz", "testdata")
	for family, file := range map[string]string{
		"TestLatin": "dejavu.ttf", "TestArabic": "arabic.ttf", "TestHan": "hanjp.otf", "TestDeva": "deva.ttf",
	} {
		rule := fonts.FontFaceRule{Family: family, Src: []fonts.Source{{Value: file}}}
		fetch := func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, name)) }
		if err := fc.AddFontFace(rule, fetch); err != nil {
			t.Fatalf("AddFontFace %s: %v", file, err)
		}
	}
	return NewContext(fc)
}

func shapingStyle() *Style {
	s := NewStyle(16, "TestLatin", "TestArabic", "TestHan", "TestDeva")
	s.Lang = "en"
	return s
}

// paragraphTexts covers what views must lay out as their own text would
// be: kerning, ligatures, punctuation, digits, quotes and brackets,
// hyphenation, soft hyphens, line feeds, tabs, spaces at the start of
// lines, fallback fonts, joining scripts and scripts without spaces.
var paragraphTexts = []string{
	"An office of flexible typography with extra\u00adordinary internationalization and another paragraph.",
	"AVATAR Toyota WAVE affine officer (Yes, “quoted” 12,345.67 — Tolkien's) ffi-ffl AWAY. " +
		"Valley, yearly; Tuesday: \"WAV\" To Ty Yo 1984 2026-12-15 http://example.com/a/b?c=d&e=f.",
	"Rivers carry stories of mountain snow down to the sea, and every bend in the water remembers a " +
		"different season of the valley. Travellers who follow them learn patience, because a long road " +
		"reveals its shape only slowly and rewards those who keep walking.",
	"Extraordinary international organizations unquestionably communicate considerably less than " +
		"representatives interconnected with incomprehensibilities.",
	"123 456 789 012 345 678 901 234 567 890 12.5% 3/4 (5) [6] {7} 8, 9; 10: 11! 12? 13.",
	"Line one\nline two with more words\n\nline four after an empty line\r\nand a CRLF line\u2029then a separator.",
	"  leading spaces and   runs   of spaces\tand\ttabs\tbetween words  at  the  end  ",
	"Latin then 漢字かな交じり文 then Latin again, 日本語の文章は空白なしで折り返される。 Done.",
	"漢字かな交じり文日本語の文章は空白なしで折り返される漢字かな交じり文日本語の文章は空白なしで折り返される。",
	"سلام عليكم ورحمة الله وبركاته مرحبا بالعالم كيف حالك اليوم صديقي العزيز",
	"Mixed سلام عليكم text with 123 and مرحبا بالعالم in a left to right paragraph.",
	"नमस्ते दुनिया यह एक परीक्षण है जिसमें कई शब्द हैं और संयुक्ताक्षर क्षत्रिय श्री",
	"overlappingfficafécombinedgraphemeswithunbreakablelongwordsandmorelettersattheend and words",
	"so\u00adft hy\u00adphens in ev\u00adery word make man\u00adual hy\u00adphen\u00adation the rule here",
}

type paragraphVariant struct {
	name  string
	style func(*Style)
}

var paragraphVariants = []paragraphVariant{
	{"normal", func(*Style) {}},
	{"auto", func(s *Style) { s.Hyphens = "auto"; s.HyphenateCharacter = "-" }},
	{"autodash", func(s *Style) { s.Hyphens = "auto" }},
	{"none", func(s *Style) { s.Hyphens = "none" }},
	{"prewrap", func(s *Style) { s.WhiteSpace = "pre-wrap" }},
	{"preline", func(s *Style) { s.WhiteSpace = "pre-line" }},
	{"breakall", func(s *Style) { s.WordBreak = "break-all" }},
	{"anywhere", func(s *Style) { s.OverflowWrap = "anywhere" }},
	{"breakword", func(s *Style) { s.OverflowWrap = "break-word" }},
	{"rtl", func(s *Style) { s.Direction = "rtl" }},
}

var paragraphWidths = []float64{23, 40, 73.5, 120, 199.25, 333}

// breakLines breaks text into lines, with SplitLine when paragraph is set,
// and otherwise with SplitFirstLine on the rest of the text after each
// line, and describes them.
func breakLines(ctx *Context, text string, style *Style, width float64, paragraph bool) []string {
	var lines []string
	for offset, n := 0, 0; offset < len(text); n++ {
		if n > 10*len(text)+10 {
			return append(lines, "no progress")
		}
		var r SplitResult
		if paragraph {
			r = SplitLine(ctx, text, offset, style, &width, 0, n == 0, false)
		} else {
			r = SplitFirstLine(ctx, text[offset:], style, &width, 0, n == 0, false)
		}
		lines = append(lines, fmt.Sprintf("%q len=%d resume=%d w=%.4f h=%.4f b=%.4f",
			r.Layout.Text, r.Length, r.ResumeIndex, r.Width, r.Height, r.Baseline))
		if r.ResumeIndex < 0 {
			break
		}
		offset += r.ResumeIndex
	}
	return lines
}

// TestSplitLineMatchesSplitFirstLine breaks texts on views of their
// paragraph and on layouts of the rest of the text after each line: the
// lines must be the same. Texts with soft hyphens are left out: see
// TestSoftHyphensOfTheNextWord.
func TestSplitLineMatchesSplitFirstLine(t *testing.T) {
	ctx := newShapingContext(t)
	for _, v := range paragraphVariants {
		style := shapingStyle()
		v.style(style)
		for i, text := range paragraphTexts {
			if strings.Contains(text, "\u00ad") {
				continue
			}
			for _, w := range paragraphWidths {
				want := breakLines(ctx, text, style, w, false)
				got := breakLines(ctx, text, style, w, true)
				if d := firstDifference(want, got); d != "" {
					t.Errorf("%s text %d width %v: %s", v.name, i, w, d)
				}
			}
		}
	}
}

func firstDifference(want, got []string) string {
	for i := range max(len(want), len(got)) {
		var w, g string
		if i < len(want) {
			w = want[i]
		}
		if i < len(got) {
			g = got[i]
		}
		if w != g {
			return fmt.Sprintf("line %d:\n got %s\nwant %s", i, g, w)
		}
	}
	return ""
}

// TestSplitLineDoesNotDependOnDrafts breaks lines on drafts of several
// lengths: where a line breaks must not depend on how much of the text
// after it was laid out.
func TestSplitLineDoesNotDependOnDrafts(t *testing.T) {
	defer func(r float64) { viewDraftRatio = r }(viewDraftRatio)
	ctx := newShapingContext(t)
	for _, v := range paragraphVariants {
		style := shapingStyle()
		v.style(style)
		for i, text := range paragraphTexts {
			for _, w := range paragraphWidths {
				viewDraftRatio = 3
				want := breakLines(ctx, text, style, w, true)
				for _, ratio := range []float64{1, 1.5, 2, 4, 8} {
					viewDraftRatio = ratio
					if d := firstDifference(want, breakLines(ctx, text, style, w, true)); d != "" {
						t.Errorf("%s text %d width %v ratio %v: %s", v.name, i, w, ratio, d)
					}
				}
			}
		}
	}
}

// TestSplitLineAcrossWindows breaks a text longer than the windows of
// paragraphs, whose lines start in several windows and some of them near
// the end of one, and keeps few paragraphs in memory.
func TestSplitLineAcrossWindows(t *testing.T) {
	ctx := newShapingContext(t)
	words := strings.Fields(paragraphTexts[2] + " " + paragraphTexts[3])
	var b strings.Builder
	for i := 0; b.Len() < 5*paragraphTile; i++ {
		b.WriteString(words[i%len(words)])
		b.WriteByte(' ')
	}
	text := b.String()
	for _, v := range paragraphVariants[:3] {
		style := shapingStyle()
		v.style(style)
		for _, w := range []float64{120, 2000} {
			want := breakLines(ctx, text, style, w, false)
			got := breakLines(ctx, text, style, w, true)
			if d := firstDifference(want, got); d != "" {
				t.Errorf("%s width %v: %s", v.name, w, d)
			}
		}
	}
	held := 0
	for _, p := range ctx.paragraphs.entries {
		if p != nil {
			held++
			if p.end-p.base > 2*paragraphTile {
				t.Errorf("window of %d bytes", p.end-p.base)
			}
		}
	}
	if held > len(ctx.paragraphs.entries) {
		t.Errorf("%d paragraphs held", held)
	}
}

// TestSplitLineFallsBack lays out on their own the texts that views
// cannot stand for: invalid UTF-8, spacing, vertical text and mixed bidi
// levels.
func TestSplitLineFallsBack(t *testing.T) {
	ctx := newShapingContext(t)
	texts := []string{
		"invalid \xff\xfe bytes in a text long enough to wrap on a few lines of text",
		paragraphTexts[10],
		paragraphTexts[1],
	}
	variants := []func(*Style){
		func(*Style) {},
		func(s *Style) { s.LetterSpacing = 1.5 },
		func(s *Style) { s.WordSpacing = 3 },
		func(s *Style) { s.WritingMode = "vertical-rl" },
	}
	for i, text := range texts {
		for j, change := range variants {
			style := shapingStyle()
			change(style)
			for _, w := range []float64{60, 150} {
				want := breakLines(ctx, text, style, w, false)
				got := breakLines(ctx, text, style, w, true)
				if d := firstDifference(want, got); d != "" {
					t.Errorf("text %d variant %d width %v: %s", i, j, w, d)
				}
			}
		}
	}
	style := shapingStyle()
	if p := ctx.paragraphFor(texts[0], 0, style); p != nil {
		t.Errorf("invalid UTF-8 is broken on a paragraph")
	}
	if p := ctx.paragraphFor(paragraphTexts[10], 0, style); p != nil {
		t.Errorf("mixed bidi levels are broken on a paragraph")
	}
	if p := ctx.paragraphFor(paragraphTexts[2], 0, style); p == nil {
		t.Errorf("plain Latin text is not broken on a paragraph")
	}
}

// TestSoftHyphensOfTheNextWord checks that only the soft hyphens of the
// word after a line decide how it is hyphenated (CSS Text 3 §5.4): a word
// without one is hyphenated as hyphens asks even when a later word has
// one, and the text up to a soft hyphen of a later word is not put on the
// line. Layouts of the rest of the text after each line looked for soft
// hyphens as far as their drafts went.
func TestSoftHyphensOfTheNextWord(t *testing.T) {
	ctx := newShapingContext(t)
	text := paragraphTexts[0]
	style := shapingStyle()
	style.Hyphens = "auto"
	style.HyphenateCharacter = "-"
	lines := breakLines(ctx, text, style, 180, true)
	if !strings.HasPrefix(lines[0], `"An office of flexible ty-"`) {
		t.Errorf("first line %s, want typography hyphenated", lines[0])
	}
	for _, w := range []float64{23, 40, 73.5} {
		for _, hyphens := range []string{"manual", "auto"} {
			style.Hyphens = hyphens
			for i, text := range []string{paragraphTexts[0], paragraphTexts[13]} {
				for offset, n := 0, 0; offset < len(text); n++ {
					r := SplitLine(ctx, text, offset, style, &w, 0, n == 0, false)
					line := r.Layout.Text
					if strings.Count(strings.TrimRight(line, " "), " ") > 0 && r.Width > w {
						t.Errorf("%s text %d width %v: line %q of %v px overflows", hyphens, i, w, line, r.Width)
					}
					if r.ResumeIndex < 0 {
						break
					}
					offset += r.ResumeIndex
				}
			}
		}
	}
	style.Hyphens = "manual"
	w := 23.0
	if r := SplitLine(ctx, paragraphTexts[13], 0, style, &w, 0, true, false); r.Layout.Text != "so\u00ad-" {
		t.Errorf("line broken at a soft hyphen: %q, want so\u00ad-", r.Layout.Text)
	}
}
