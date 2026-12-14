package layout

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

func textBox(t testing.TB, source string) *boxes.TextBox {
	t.Helper()
	for _, box := range parseBoxes(t, source, "p") {
		if text, ok := box.(*boxes.TextBox); ok {
			return text
		}
	}
	t.Fatal("paragraph contains no text")
	return nil
}

func TestSplitTextResumesAtUTF8ByteOffsets(t *testing.T) {
	box := textBox(t, `<p style="font: 10px/2 testfont">é ab cd`)
	ctx := &Context{Text: linebreak.NewContext(box.Style.Context().FontConfig)}
	result := splitTextBox(ctx, box, 20, 3, true)
	if result.Box.Text != "ab" || result.ResumeIndex == nil || *result.ResumeIndex != 6 {
		t.Fatalf("split = %q at %v, want ab at byte 6", result.Box.Text, result.ResumeIndex)
	}
	if result.Box.Width.V != 20 || result.Box.Height.V != 10 || result.Box.MarginHeight() != 20 {
		t.Fatalf("text size = %v x %v, line height %g", result.Box.Width, result.Box.Height, result.Box.MarginHeight())
	}
	if box.Text != "é ab cd" || box.Layout != nil {
		t.Fatal("splitting changed the source text")
	}
}

func TestSplitTextDistinguishesPreservedBreaks(t *testing.T) {
	box := textBox(t, "<p style='font: 10px testfont; white-space: pre'>ab\ncd")
	ctx := &Context{Text: linebreak.NewContext(box.Style.Context().FontConfig)}
	result := splitTextBox(ctx, box, 100, 0, true)
	if result.Box.Text != "ab" || result.ResumeIndex == nil || *result.ResumeIndex != 3 || !result.PreservedLineBreak {
		t.Fatalf("preserved break: %#v", result)
	}
}

func TestSkipLeadingWhitespaceRetainsNestedContinuation(t *testing.T) {
	paragraph := parseBox(t, `<p>ab`, "p")
	line := boxes.ChildrenOf(paragraph)[0]
	text := boxes.ChildrenOf(line)[0].(*boxes.TextBox).CopyWithText(" ab")
	span := boxes.NewInlineBox("span", text.Style, text.Element, []boxes.Box{text})
	line.(boxes.Parent).ParentBase().Children = []boxes.Box{span}
	resume, exhausted := skipFirstWhitespace(line, nil)
	if exhausted {
		t.Fatal("nonempty line was exhausted")
	}
	if !resume.Equal(ResumeAt{0: {0: {1: nil}}}) {
		t.Fatalf("whitespace continuation = %v", resume)
	}
}

func TestSplitTextOfALoneSpaceWithWordSpacing(t *testing.T) {
	box := textBox(t, `<p style="font: 10px testfont; white-space: pre-wrap; word-spacing: 2px"> fhejaje if jdej `)
	ctx := &Context{Text: linebreak.NewContext(box.Style.Context().FontConfig)}
	result := splitTextBox(ctx, box, 50, 0, false)
	if result.ResumeIndex == nil || *result.ResumeIndex != 1 {
		t.Fatalf("resume = %v, want 1", result.ResumeIndex)
	}
	if result.PreservedLineBreak {
		t.Fatal("the zero-width space is not a preserved break")
	}
}

func TestSplitTextReusesTheSplitOfTheSameLine(t *testing.T) {
	box := textBox(t, `<p style="font: 10px testfont">ab cd ef gh`)
	ctx := &Context{Text: linebreak.NewContext(box.Style.Context().FontConfig)}
	first := splitTextBox(ctx, box, 50, 3, true)
	again := splitTextBox(ctx, box, 50, 3, true)
	if first.Box == again.Box {
		t.Fatal("each split must return its own fragment, as the layout moves it")
	}
	if first.Box.Layout != again.Box.Layout {
		t.Fatal("the same line was split twice")
	}
	if first.Box.Text != again.Box.Text || *first.ResumeIndex != *again.ResumeIndex ||
		first.Box.Width != again.Box.Width || first.Box.MarginTop != again.Box.MarginTop ||
		*first.Box.Baseline != *again.Box.Baseline || first.Box.Baseline == again.Box.Baseline {
		t.Fatalf("reused split differs: %#v, %#v", first, again)
	}
	for _, other := range []textResult{
		splitTextBox(ctx, box, 30, 3, true),
		splitTextBox(ctx, box, 50, 0, true),
		splitTextBox(ctx, box, 50, 3, false),
	} {
		if other.Box.Layout == first.Box.Layout {
			t.Fatal("a split with other arguments was reused")
		}
	}
	box.JustificationSpacing = 1
	if splitTextBox(ctx, box, 50, 3, true).Box.Layout == first.Box.Layout {
		t.Fatal("a split with another justification spacing was reused")
	}
}

func TestIntrinsicTextWidthsAreMeasuredOnce(t *testing.T) {
	box := textBox(t, `<p style="font: 10px testfont">ab cd efg`)
	ctx := &Context{Text: linebreak.NewContext(box.Style.Context().FontConfig)}
	style := box.Style.LineBreakStyle()
	first := ctx.textLineWidths(box.Text, style, 0, true, true, false)
	again := ctx.textLineWidths(box.Text, style, 0, true, true, false)
	if len(first.widths) != 3 || first.widths[0] != 20 || first.widths[2] != 30 || first.stopped {
		t.Fatalf("min-content lines = %+v, want 20, 20, 30", first)
	}
	if &first.widths[0] != &again.widths[0] {
		t.Fatal("the same text was measured twice")
	}
	if max := ctx.textLineWidths(box.Text, style, 0, true, false, false); len(max.widths) != 1 || max.widths[0] != 90 {
		t.Fatalf("max-content lines = %+v, want 90", max)
	}
	if line := ctx.textLineWidths(box.Text, style, 0, true, true, true); len(line.widths) != 1 || !line.stopped {
		t.Fatalf("first line = %+v, want one line that stops", line)
	}
}

// A line split again costs the fragment, its baseline and its resume
// index, not the split.
func TestSplittingALineAgainOnlyAllocatesTheFragment(t *testing.T) {
	box := textBox(t, `<p style="font: 10px testfont">ab cd ef gh ij kl mn op`)
	ctx := &Context{Text: linebreak.NewContext(box.Style.Context().FontConfig)}
	splitTextBox(ctx, box, 50, 3, true)
	if allocs := testing.AllocsPerRun(100, func() { splitTextBox(ctx, box, 50, 3, true) }); allocs > 3 {
		t.Fatalf("splitting a line again allocates %g times, want at most 3", allocs)
	}
}

func TestMeasuringATextAgainAllocatesNothing(t *testing.T) {
	box := textBox(t, `<p style="font: 10px testfont">ab cd ef gh ij kl mn op`)
	ctx := &Context{Text: linebreak.NewContext(box.Style.Context().FontConfig)}
	style := box.Style.LineBreakStyle()
	ctx.textLineWidths(box.Text, style, 0, true, true, false)
	if allocs := testing.AllocsPerRun(100, func() { ctx.textLineWidths(box.Text, style, 0, true, true, false) }); allocs != 0 {
		t.Fatalf("measuring a text again allocates %g times", allocs)
	}
}

func BenchmarkSplitTextBoxAgain(b *testing.B) {
	box := textBox(b, `<p style="font: 10px testfont">ab cd ef gh ij kl mn op qr st uv wx yz`)
	ctx := &Context{Text: linebreak.NewContext(box.Style.Context().FontConfig)}
	b.ReportAllocs()
	for b.Loop() {
		splitTextBox(ctx, box, 50, 3, true)
	}
}
