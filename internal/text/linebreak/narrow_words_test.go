package linebreak

import (
	"runtime"
	"strings"
	"testing"
)

// splitAll splits text into lines of width w and returns the number of
// lines and the bytes allocated meanwhile.
func splitAll(t *testing.T, ctx *Context, text string, style *Style, w float64) (lines int, allocated uint64) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for skip := 0; skip < len(text); {
		r := SplitFirstLine(ctx, text[skip:], style, width(w), 0, true, false)
		lines++
		if r.ResumeIndex < 0 {
			break
		}
		if r.ResumeIndex == 0 {
			t.Fatalf("width %v: no progress at %d", w, skip)
		}
		skip += r.ResumeIndex
	}
	runtime.ReadMemStats(&after)
	return lines, after.TotalAlloc - before.TotalAlloc
}

// A paragraph whose lines hold a word or two laid out the whole rest of the
// paragraph for each line, when the draft of the line did not show where
// the next one could start: 64 kB of words in a narrow column took minutes.
// The work of each line is now bounded by its own length.
func TestNarrowLinesOfWordsAreLinear(t *testing.T) {
	ctx := newTestContext(t)
	const words = 4000
	text := strings.Repeat("a ", words)
	// Glyphs of the test font are 16 px wide: one word per line up to
	// 47 px, two up to 79 px.
	for _, tc := range []struct {
		width   float64
		perLine int
	}{{16, 1}, {20, 1}, {40, 1}, {48, 2}, {63, 2}} {
		lines, allocated := splitAll(t, ctx, text, testStyle(), tc.width)
		if want := words / tc.perLine; lines != want {
			t.Errorf("width %v: %d lines, want %d", tc.width, lines, want)
		}
		// About 10 kB per line; the whole rest of the text is 100 times
		// more on average.
		if limit := uint64(words) * 64 << 10; allocated > limit {
			t.Errorf("width %v: %d MB allocated, want at most %d MB", tc.width, allocated>>20, limit>>20)
		}
	}
}

// Rests of paragraphs up to maxWholeText bytes are still laid out whole,
// so lines that overflow a narrow box break as before at a soft hyphen far
// into the text.
func TestShortRestsAreLaidOutWhole(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	style.Hyphens = "manual"
	text := "wordwordab wordxababwordaax  abwordabx ab x   xab\u00adx     "
	r := SplitFirstLine(ctx, text, style, width(12), 0, true, false)
	if want := strings.Index(text, "\u00ad") + len("\u00ad"); r.Length != want {
		t.Errorf("first line of %d bytes, want %d", r.Length, want)
	}
}

// Text without spaces that can break between its characters, such as
// ideographs, laid out the whole rest of the paragraph for each line in a
// box narrower than four times the font size, which made 18 kB in a narrow
// column take a minute.
func TestNarrowLinesOfIdeographsAreLinear(t *testing.T) {
	ctx := newTestContext(t)
	const chars = 8000
	text := strings.Repeat("漢", chars)
	for _, w := range []float64{16, 20, 31} {
		lines, allocated := splitAll(t, ctx, text, testStyle(), w)
		if lines < chars/2 {
			t.Errorf("width %v: %d lines for %d characters", w, lines, chars)
		}
		if limit := uint64(chars) * 64 << 10; allocated > limit {
			t.Errorf("width %v: %d MB allocated, want at most %d MB", w, allocated>>20, limit>>20)
		}
	}
}
