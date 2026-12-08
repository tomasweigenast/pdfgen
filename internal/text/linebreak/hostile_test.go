package linebreak

import (
	"math"
	"strings"
	"time"

	"testing"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// TestTabWithoutAnyFont lays out tabs when no font is available at all: the
// tab run has a glyph but no face, and measuring it must not crash.
func TestTabWithoutAnyFont(t *testing.T) {
	ctx := NewContext(fonts.NewFontConfiguration(fonts.WithoutSystemFonts()))
	for _, text := range []string{"\t\n", "a\tb\nc", "\t"} {
		for _, ws := range []string{"pre", "normal", "pre-wrap"} {
			style := testStyle()
			style.WhiteSpace = ws
			r := SplitFirstLine(ctx, text, style, width(50), 0, true, false)
			if r.Height != 0 {
				t.Errorf("%q %s: height %v, want 0 without a font", text, ws, r.Height)
			}
			r.Layout.Reactivate(style)
			_ = r.Layout.FirstLine()
		}
	}
}

// TestInvalidTabSizes lays out tabs with tab sizes that are negative, not
// finite or far larger than any page: none may crash, and none may lay out
// a string of spaces as long as the tab size.
func TestInvalidTabSizes(t *testing.T) {
	ctx := newTestContext(t)
	for _, ts := range []TabSize{
		{Spaces: -5}, {Spaces: 1 << 30}, {Spaces: math.MaxInt},
		{Length: -5, IsLength: true}, {Length: math.NaN(), IsLength: true},
		{Length: math.Inf(1), IsLength: true}, {Length: 1e300, IsLength: true},
	} {
		style := testStyle()
		style.WhiteSpace = "pre"
		style.TabSize = ts
		start := time.Now()
		r := SplitFirstLine(ctx, "a\tb", style, width(100), 0, true, false)
		if elapsed := time.Since(start); elapsed > 2*timeScale*time.Second {
			t.Errorf("%+v: took %v", ts, elapsed)
		}
		if math.IsNaN(r.Width) || math.IsInf(r.Width, 0) || r.Width < 32 {
			t.Errorf("%+v: width %v", ts, r.Width)
		}
	}
}

// TestTabSizeInSpacesMatchesTheSpaces checks the tab stop of a large tab
// size against the width of the spaces it stands for.
func TestTabSizeInSpacesMatchesTheSpaces(t *testing.T) {
	ctx := newTestContext(t)
	for _, n := range []int{1, 2, 8, 100, 1000} {
		style := testStyle()
		style.WhiteSpace = "pre"
		style.LetterSpacing = 1.5
		style.WordSpacing = 2.25
		style.TabSize = TabSize{Spaces: n}
		r := SplitFirstLine(ctx, "\tb", style, nil, 0, true, false)
		spaces := SplitFirstLine(ctx, strings.Repeat(" ", n), style, nil, 0, true, false)
		want := math.RoundToEven(spaces.Width) + 16 + 1.5
		if r.Width != want {
			t.Errorf("tab-size %d: width %v, want %v", n, r.Width, want)
		}
	}
}

// TestTabAfterAVeryWideLine places a tab after text whose letter-spacing
// makes it millions of tab stops wide: finding the next stop must not walk
// through all of them.
func TestTabAfterAVeryWideLine(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	style.WhiteSpace = "pre"
	style.LetterSpacing = 1e6
	style.TabSize = TabSize{Length: 1, IsLength: true}
	start := time.Now()
	SplitFirstLine(ctx, strings.Repeat("a", 2000)+"\tb", style, nil, 0, true, false)
	if elapsed := time.Since(start); elapsed > 2*timeScale*time.Second {
		t.Errorf("took %v", elapsed)
	}
}

// TestVeryLongWordWidth measures a word wider than 2^31 units of 1/1024 px.
func TestVeryLongWordWidth(t *testing.T) {
	ctx := newTestContext(t)
	r := SplitFirstLine(ctx, strings.Repeat("a", 200000), testStyle(), width(100), 0, true, false)
	if want := 200000 * 16.0; r.Width != want {
		t.Errorf("width %v, want %v", r.Width, want)
	}
}

// TestNonFiniteSpacing gives letter-spacing and word-spacing values that are
// not finite or too large for glyph advances: line sizes must stay finite
// and the line must still break where it fits.
func TestNonFiniteSpacing(t *testing.T) {
	ctx := newTestContext(t)
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e300, -1e300, 3e6} {
		for _, letter := range []bool{true, false} {
			style := testStyle()
			if letter {
				style.LetterSpacing = v
			} else {
				style.WordSpacing = v
			}
			r := SplitFirstLine(ctx, "hello world foo", style, width(100), 0, true, false)
			if math.IsNaN(r.Width) || math.IsInf(r.Width, 0) || math.Abs(r.Width) > 1e7 {
				t.Errorf("spacing %v (letter %v): width %v", v, letter, r.Width)
			}
			if r.ResumeIndex == 0 {
				t.Errorf("spacing %v (letter %v): no progress", v, letter)
			}
		}
	}
}

// TestHyphenationOfLongUnbreakableText hyphenates text with no break
// opportunity but soft hyphens, or with words joined by no-break spaces:
// trying every hyphenation point of the whole text used to be quadratic.
func TestHyphenationOfLongUnbreakableText(t *testing.T) {
	ctx := newTestContext(t)
	for name, c := range map[string]struct {
		text  string
		width float64
		set   func(*Style)
	}{
		"soft hyphens": {strings.Repeat("ab\u00ad", 4000), 30, func(*Style) {}},
		"no-break spaces": {strings.Repeat("ab\u00a0", 8000), 100, func(s *Style) {
			s.Lang, s.Hyphens = "en", "auto"
		}},
	} {
		style := testStyle()
		c.set(style)
		start := time.Now()
		r := SplitFirstLine(ctx, c.text, style, width(c.width), 0, true, false)
		if elapsed := time.Since(start); elapsed > timeScale*time.Second {
			t.Errorf("%s: took %v", name, elapsed)
		}
		if r.ResumeIndex == 0 {
			t.Errorf("%s: no progress", name)
		}
	}
}

// TestBreakingALongWordAnywhere breaks a long word into lines of one or a
// few characters: each line used to lay out the whole rest of the word.
func TestBreakingALongWordAnywhere(t *testing.T) {
	ctx := newTestContext(t)
	text := strings.Repeat("a", 4000)
	for _, set := range []func(*Style){
		func(s *Style) { s.WordBreak = "break-all" },
		func(s *Style) { s.OverflowWrap = "anywhere" },
	} {
		for _, w := range []float64{30, 200} {
			style := testStyle()
			set(style)
			start := time.Now()
			lines := 0
			for skip := 0; skip < len(text); lines++ {
				r := SplitFirstLine(ctx, text[skip:], style, width(w), 0, true, false)
				if r.ResumeIndex == 0 {
					t.Fatalf("width %v: no progress at %d", w, skip)
				}
				if r.ResumeIndex < 0 {
					lines++
					break
				}
				skip += r.ResumeIndex
			}
			if elapsed := time.Since(start); elapsed > 3*timeScale*time.Second {
				t.Errorf("width %v: took %v", w, elapsed)
			}
			perLine := max(int(w/16), 1)
			if want := (len(text) + perLine - 1) / perLine; style.OverflowWrap == "anywhere" && lines != want {
				t.Errorf("width %v: %d lines, want %d", w, lines, want)
			}
		}
	}
}

// TestInvalidUTF8 breaks text holding bytes that are not UTF-8: offsets
// must index the text as given, not its decoded form.
func TestInvalidUTF8(t *testing.T) {
	ctx := newTestContext(t)
	text := "\xad0 \xad0\xff\xfe abc"
	for skip := 0; skip < len(text); {
		r := SplitFirstLine(ctx, text[skip:], testStyle(), width(1), 0, true, false)
		if r.Length > len(text)-skip || r.ResumeIndex == 0 || r.ResumeIndex > len(text)-skip {
			t.Fatalf("at %d: length %d, resume %d", skip, r.Length, r.ResumeIndex)
		}
		if r.ResumeIndex < 0 {
			break
		}
		skip += r.ResumeIndex
	}
}

// TestLoneSpaceWithWordSpacing checks that the zero-width space laid out
// after a lone space is not counted in its length.
func TestLoneSpaceWithWordSpacing(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	style.WhiteSpace = "pre"
	style.WordSpacing = 3
	if r := SplitFirstLine(ctx, " ", style, width(30), 0, false, false); r.Length != 1 {
		t.Errorf("length %d, want 1", r.Length)
	}
}

// TestNarrowDraftEndingInSpaces keeps a word that fits on the first line
// when the start of the text first laid out ends inside a run of spaces.
func TestNarrowDraftEndingInSpaces(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	for _, start := range []bool{true, false} {
		r := SplitFirstLine(ctx, " a     b", style, width(35), 0, start, false)
		if r.Length != 2 || r.ResumeIndex != 3 {
			t.Errorf("line start %v: length %d, resume at %d, want 2 and 3", start, r.Length, r.ResumeIndex)
		}
	}
}
