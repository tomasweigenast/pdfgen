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
		if elapsed := time.Since(start); elapsed > 2*time.Second {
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
	if elapsed := time.Since(start); elapsed > 2*time.Second {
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
