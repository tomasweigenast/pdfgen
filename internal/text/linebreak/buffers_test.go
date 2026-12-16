package linebreak

import (
	"slices"
	"strings"
	"testing"
)

// longParagraph is a paragraph of a few hundred words, long enough to be cut
// into many lines.
var longParagraph = strings.Repeat("Lorem ipsum dolor sit amet, consectetur adipiscing elit. ", 40)

// splitAllLines cuts text into lines of maxWidth px, as inline layout does.
func splitAllLines(ctx *Context, text string, style *Style, maxWidth float64) int {
	lines := 0
	for text != "" {
		r := SplitFirstLine(ctx, text, style, &maxWidth, 0, true, false)
		lines++
		if r.ResumeIndex < 0 {
			break
		}
		text = text[r.ResumeIndex:]
	}
	return lines
}

func BenchmarkSplitLongParagraph(b *testing.B) {
	ctx := newTestContext(b)
	style := testStyle()
	b.ReportAllocs()
	for b.Loop() {
		splitAllLines(ctx, longParagraph, style, 400)
	}
}

func TestSplittingALongParagraphReusesBuffers(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	lines := splitAllLines(ctx, longParagraph, style, 400)
	allocs := testing.AllocsPerRun(5, func() { splitAllLines(ctx, longParagraph, style, 400) })
	// Each line shapes its words and builds its runs; the characters,
	// offsets, spacing, break attributes and clusters of the text tried are
	// not allocated again for every attempt.
	const maxPerLine = 150
	if perLine := allocs / float64(lines); perLine > maxPerLine {
		t.Errorf("%.0f allocations for %d lines, %.0f a line, want at most %d", allocs, lines, perLine, maxPerLine)
	}
}

// sameLines reports whether two lines have the same glyphs at the same
// places.
func sameLines(t *testing.T, got, want *Line) {
	t.Helper()
	if got.Start != want.Start || got.Length != want.Length || got.RTL != want.RTL || len(got.Runs) != len(want.Runs) {
		t.Fatalf("line %+v, want %+v", got, want)
	}
	for i, r := range got.Runs {
		w := want.Runs[i]
		if r.Face != w.Face || r.Start != w.Start || r.End != w.End || r.Level != w.Level || !slices.Equal(r.Glyphs, w.Glyphs) {
			t.Errorf("run %d is %+v, want %+v", i, r, w)
		}
	}
}

func TestSplitLayoutDropsItsLinesUntilUsed(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	style.LetterSpacing = 1
	for _, text := range []string{"short", longParagraph, "tab\tstop and more words"} {
		kept := splitFirstLine(ctx, text, style, width(200), 0, true, false, nil, view{})
		r := SplitFirstLine(ctx, text, style, width(200), 0, true, false)
		if r.Layout.textBuffers != nil || r.Layout.line != nil {
			t.Errorf("%.10q: the split layout keeps its shaped text", text)
		}
		if r.Length != kept.Length || r.ResumeIndex != kept.ResumeIndex || r.Width != kept.Width || r.Baseline != kept.Baseline {
			t.Errorf("%.10q: split %+v, want %+v", text, r, kept)
		}
		sameLines(t, r.Layout.FirstLine(), kept.Layout.FirstLine())

		kept.Layout.Reactivate(style)
		r.Layout.release()
		r.Layout.Reactivate(style)
		sameLines(t, r.Layout.FirstLine(), kept.Layout.FirstLine())
	}
}

func TestSplitLayoutKnowsItsDirectionWithoutLayingOut(t *testing.T) {
	ctx := newTestContext(t)
	for _, direction := range []string{"ltr", "rtl"} {
		style := testStyle()
		style.Direction = direction
		r := SplitFirstLine(ctx, "ab cd", style, width(200), 0, true, false)
		if got := r.Layout.FirstLineRTL(); got != (direction == "rtl") {
			t.Errorf("%s: FirstLineRTL() = %v", direction, got)
		}
		if r.Layout.line != nil {
			t.Errorf("%s: the direction was found by laying the text out again", direction)
		}
		if got := r.Layout.FirstLine().RTL; got != (direction == "rtl") {
			t.Errorf("%s: FirstLine().RTL = %v", direction, got)
		}
	}
}

func TestDraftResetsOffsetsAndSpacingBetweenTexts(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	l := newLayout(ctx, style, 0, nil)
	l.reuse = true
	style.WordSpacing = 2
	l.SetText("café au lait")
	if l.byteOffset(4) != 5 || l.runeIndex(5) != 4 || len(l.spacing) == 0 {
		t.Fatal("multibyte text did not record its byte offsets and word spacing")
	}

	style.WordSpacing = 0
	l.SetText("plain text")
	if len(l.offsets) != 0 || len(l.spacing) != 0 || len(l.spaced) != 0 {
		t.Fatal("unspaced ASCII text kept explicit offsets or spacing")
	}
	sameLines(t, l.FirstLine(), NewLayout(ctx, "plain text", style, nil, 0).FirstLine())

	l.SetText("\xffx")
	if l.byteOffset(1) != 3 || l.runeIndex(3) != 1 {
		t.Fatal("invalid UTF-8 did not use offsets in the replacement-character encoding")
	}
}

func TestReactivatedLayoutReusesARecentLineAndRebuildsAnEvictedOne(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	style.WordSpacing = 2
	l := SplitFirstLine(ctx, "recent line", style, width(200), 1, true, false).Layout
	l.Reactivate(style)
	first := l.FirstLine()
	if l.Released() || l.textBuffers != nil || l.line != first || l.FirstLine() != first {
		t.Fatal("reactivated layout did not keep its recent line and discard the input buffers")
	}
	for range len(ctx.drawnLines.lines) {
		other := NewLayout(ctx, "other text", style, nil, 0)
		other.Reactivate(style)
		other.FirstLine()
	}
	if l.line != nil {
		t.Fatal("reactivated layout kept an evicted line")
	}
	sameLines(t, l.FirstLine(), first)
}
