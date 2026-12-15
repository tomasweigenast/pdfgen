package linebreak

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

func widthTestRun(tb testing.TB) (*Layout, *item, []Glyph) {
	tb.Helper()
	text := strings.Repeat("layout ", 32)
	layout := NewLayout(newTestContext(tb), text, testStyle(), nil, 0)
	it := &item{end: len(text)}
	glyphs := make([]Glyph, len(text))
	for i := range glyphs {
		glyphs[i] = Glyph{Glyph: shape.Glyph{Cluster: int32(i), XAdvance: 1024}}
	}
	return layout, it, glyphs
}

func TestLogicalWidthsAllocatesOnlyItsResult(t *testing.T) {
	layout, it, glyphs := widthTestRun(t)
	allocs := testing.AllocsPerRun(100, func() {
		// Measure fresh layouts, as used when splitting each line.
		copy := *layout
		widths := copy.logicalWidths(it, glyphs)
		if len(widths) != len(glyphs) || widths[len(widths)-1] != 1024 {
			t.Fatalf("unexpected character widths: %v", widths)
		}
	})
	if allocs > 1 {
		t.Errorf("logical widths allocate %.1f times, want at most one allocation", allocs)
	}
}

func BenchmarkLogicalWidths(b *testing.B) {
	layout, it, glyphs := widthTestRun(b)
	b.ReportAllocs()
	for b.Loop() {
		copy := *layout
		copy.logicalWidths(it, glyphs)
	}
}

type shapeCounter struct {
	shape.Shaper
	calls, subruns int
}

func (c *shapeCounter) Shape(r shape.Run) []shape.Glyph {
	c.calls++
	if r.Start > 0 {
		c.subruns++
	}
	return c.Shaper.Shape(r)
}

func TestLineKeepsWholeItemGlyphsWhenItFits(t *testing.T) {
	ctx := newTestContext(t)
	counter := &shapeCounter{Shaper: ctx.Shaper}
	ctx.Shaper = counter
	line := NewLayout(ctx, "whole item", testStyle(), width(1000), 0).FirstLine()
	if len(line.Runs) != 1 || len(line.Runs[0].Glyphs) == 0 {
		t.Fatalf("expected one shaped run, got %v", line.Runs)
	}
	if counter.calls != 1 {
		t.Errorf("shaped a whole item %d times, want once", counter.calls)
	}
}

func TestSplitReusesTransientGlyphStorage(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	available := width(400)
	text := strings.Repeat("Lorem ipsum dolor sit amet ", 10)
	allocs := testing.AllocsPerRun(100, func() {
		SplitFirstLine(ctx, text, style, available, 0, true, false)
	})
	if allocs > 41 {
		t.Errorf("splitting a warm draft allocates %.1f times, want at most 41", allocs)
	}
}

func BenchmarkSplitWarmDraft(b *testing.B) {
	ctx := newTestContext(b)
	style := testStyle()
	available := width(400)
	text := strings.Repeat("Lorem ipsum dolor sit amet ", 10)
	b.ReportAllocs()
	for b.Loop() {
		SplitFirstLine(ctx, text, style, available, 0, true, false)
	}
}

func TestFirstLineReturnsNextOffsetWithoutShapingTheRemainder(t *testing.T) {
	ctx := newTestContext(t)
	counter := &shapeCounter{Shaper: ctx.Shaper}
	ctx.Shaper = counter
	layout := NewLayout(ctx, "first second third", testStyle(), width(90), 0)
	line, next := layout.FirstLineAndRemainder()
	if next != len("first ") || line.Length != next {
		t.Fatalf("first line length %d, next offset %d", line.Length, next)
	}
	if counter.subruns != 0 {
		t.Errorf("shaped the remainder %d times", counter.subruns)
	}
}

func TestPrintableLatinItemizationUsesNoUnicodeScratch(t *testing.T) {
	ctx := newTestContext(t)
	layout := NewLayout(ctx, strings.Repeat("The (quick) fox! ", 16), testStyle(), nil, 0)
	allocs := testing.AllocsPerRun(100, func() {
		items := layout.itemize(0, len(layout.runes))
		if len(items) != 1 || items[0].rtl() {
			t.Fatalf("expected one left-to-right item, got %v", items)
		}
	})
	if allocs > 2 {
		t.Errorf("itemizing printable Latin allocates %.1f times, want at most two allocations", allocs)
	}
}

func BenchmarkItemizeLatin(b *testing.B) {
	ctx := newTestContext(b)
	layout := NewLayout(ctx, strings.Repeat("The (quick) fox! ", 16), testStyle(), nil, 0)
	b.ReportAllocs()
	for b.Loop() {
		layout.itemize(0, len(layout.runes))
	}
}

func TestWarmParagraphBreakAttributesReuseStorage(t *testing.T) {
	layout := breakAttributesTestLayout(t)
	allocs := testing.AllocsPerRun(100, func() {
		clear(layout.attrs)
		layout.paragraphAttrs(0, len(layout.runes))
	})
	// The segmenter can allocate once with race instrumentation.
	if allocs > 1 {
		t.Errorf("computing break attributes allocates %.1f times, want at most one allocation", allocs)
	}
}

func breakAttributesTestLayout(t testing.TB) *Layout {
	t.Helper()
	text := strings.Repeat("Latin and Ελληνικά, with soft hy\u00adphens. ", 4)
	layout := NewLayout(newTestContext(t), text, testStyle(), nil, 0)
	layout.attrs = make([]logAttr, len(layout.runes)+1)
	return layout
}

func BenchmarkParagraphBreakAttributes(b *testing.B) {
	layout := breakAttributesTestLayout(b)
	b.ReportAllocs()
	for b.Loop() {
		clear(layout.attrs)
		layout.paragraphAttrs(0, len(layout.runes))
	}
}

func TestBreakPointOnlyComputesLineBoundaries(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		if offset, ok := NextBreakPoint("next line", "en"); !ok || offset != len("next ") {
			t.Fatalf("next break = %d, %v", offset, ok)
		}
	})
	if allocs > 3 {
		t.Errorf("finding the next break allocates %.1f times, want at most three allocations", allocs)
	}
}

func BenchmarkNextBreakPoint(b *testing.B) {
	const text = "The (quick) fox jumps over the fence. Where did it go?"
	b.ReportAllocs()
	for b.Loop() {
		NextBreakPoint(text, "en")
	}
}

type lineBatchCounter struct {
	shape.Shaper
	batches int
}

func (c *lineBatchCounter) ShapeBatch(runs []shape.Run, out [][]shape.Glyph) {
	c.batches++
	shape.ShapeBatch(c.Shaper, runs, out)
}

func TestUnwrappedLineBatchesAdjacentItems(t *testing.T) {
	ctx := newTestContext(t)
	counter := &lineBatchCounter{Shaper: shape.GoText{}}
	ctx.Shaper = shape.NewCache(shape.Guard(counter))
	style := testStyle()
	style.WordSpacing = 1
	text := "office affine word"
	got := NewLayout(ctx, text, style, nil, 0).FirstLine()
	ctx.Shaper = shape.NewCache(shape.Guard(shape.GoText{}))
	want := NewLayout(ctx, text, style, nil, 0).FirstLine()
	sameLines(t, got, want)
	if counter.batches != 1 {
		t.Errorf("used %d batches for an unwrapped line, want one", counter.batches)
	}
}

func TestUnwrappedPrintableTextDefersBreakAttributes(t *testing.T) {
	ctx := newTestContext(t)
	layout := NewLayout(ctx, "A (simple) line of text.", testStyle(), nil, 0)
	line := layout.FirstLine()
	if len(layout.attrs) != 0 {
		t.Error("computed break attributes for the unwrapped line")
	}
	if nextBreakPoint(layout.logAttrs()) < 0 {
		t.Error("deferred break attributes did not include line breaks")
	}
	if layout.FirstLine() != line {
		t.Error("requesting attributes replaced the shaped line")
	}
}

func BenchmarkUnwrappedPrintableLine(b *testing.B) {
	ctx := newTestContext(b)
	style := testStyle()
	const text = "Shaping office and affine ligatures in an unwrapped line."
	b.ReportAllocs()
	for b.Loop() {
		NewLayout(ctx, text, style, nil, 0).FirstLine()
	}
}

func TestEllipsizeReusesTheEllipsisWhileCuttingOneRun(t *testing.T) {
	ctx := newTestContext(t)
	counter := &shapeCounter{Shaper: ctx.Shaper}
	ctx.Shaper = counter
	layout := NewLayout(ctx, strings.Repeat("text ", 32), testStyle(), nil, 0)
	layout.EllipsizeEnd(48)
	layout.FirstLine()
	if counter.calls != 2 {
		t.Errorf("shaped %d times, want once each for the run and the ellipsis", counter.calls)
	}
}

func BenchmarkEllipsizeLongLine(b *testing.B) {
	ctx := newTestContext(b)
	style := testStyle()
	text := strings.Repeat("text ", 32)
	b.ReportAllocs()
	for b.Loop() {
		layout := NewLayout(ctx, text, style, nil, 0)
		layout.EllipsizeEnd(48)
		layout.FirstLine()
	}
}
