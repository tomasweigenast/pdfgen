package linebreak

import (
	"fmt"
	"testing"
)

// sameLine reports the first difference between two lines, ignoring the
// shaper flags of the glyphs, which only tell where the shaped text may be
// cut.
func sameLine(a, b *Line) string {
	if a.Start != b.Start || a.Length != b.Length || a.RTL != b.RTL || len(a.Runs) != len(b.Runs) {
		return fmt.Sprintf("line %d+%d rtl=%v runs=%d, want %d+%d rtl=%v runs=%d",
			a.Start, a.Length, a.RTL, len(a.Runs), b.Start, b.Length, b.RTL, len(b.Runs))
	}
	for i, ra := range a.Runs {
		rb := b.Runs[i]
		if ra.Face != rb.Face || ra.Size != rb.Size || ra.Start != rb.Start || ra.End != rb.End ||
			ra.Level != rb.Level || ra.Script != rb.Script || ra.Orientation != rb.Orientation ||
			ra.Ellipsis != rb.Ellipsis || ra.tab != rb.tab || ra.spacing != rb.spacing || len(ra.Glyphs) != len(rb.Glyphs) {
			return fmt.Sprintf("run %d: %d..%d level %d spacing %d with %d glyphs, want %d..%d level %d spacing %d with %d glyphs",
				i, ra.Start, ra.End, ra.Level, ra.spacing, len(ra.Glyphs), rb.Start, rb.End, rb.Level, rb.spacing, len(rb.Glyphs))
		}
		for j, ga := range ra.Glyphs {
			gb := rb.Glyphs[j]
			if ga.ID != gb.ID || ga.Cluster != gb.Cluster || ga.XAdvance != gb.XAdvance || ga.YAdvance != gb.YAdvance ||
				ga.XOffset != gb.XOffset || ga.YOffset != gb.YOffset || ga.Empty != gb.Empty || ga.Failed() != gb.Failed() {
				return fmt.Sprintf("run %d glyph %d: %+v, want %+v", i, j, ga, gb)
			}
		}
	}
	return ""
}

// The line a split keeps is the line drawing lays out again, with or
// without justification.
func TestKeptLineIsTheLineLaidOutAgain(t *testing.T) {
	ctx := newShapingContext(t)
	texts := append([]string{
		"Dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore.",
		"  leading and trailing  spaces   and no-break spaces  ",
		"office affine waffles fi fl ffi AVA To Ty We Yo. “Quoted” — dashes – and ‘single’ …",
		"a b c d e f g h i j k l m n o p q r s t u v w x y z",
	}, paragraphTexts...)
	var derived, rebuilt, lines int
	for _, text := range texts {
		for _, v := range paragraphVariants {
			if v.name == "rtl" {
				continue
			}
			for _, w := range []float64{60, 140, 260, 520} {
				style := shapingStyle()
				v.style(style)
				for offset := 0; offset < len(text); {
					r := SplitLineKeeping(ctx, text, offset, style, &w, 0, true, false)
					if r.Layout.kept == nil {
						if r.Layout.Text != "" {
							rebuilt++
						}
					}
					for _, j := range []float64{0, 0.0001, 2.5, 7.25, -0.75, 40} {
						a, b := *r.Layout, *r.Layout
						a.JustificationSpacing, b.JustificationSpacing = j, j
						b.kept = nil
						a.Reactivate(style)
						b.Reactivate(style)
						if a.kept != nil && j != 0 {
							c := *r.Layout
							c.JustificationSpacing = j
							if c.justified(c.kept) != nil {
								derived++
							}
						}
						lines++
						if d := sameLine(a.FirstLine(), b.FirstLine()); d != "" {
							t.Fatalf("%s %q at %d width %v justification %v: %s", v.name, text[offset:offset+r.Length], offset, w, j, d)
						}
						if a.Text != b.Text || a.nextLine != b.nextLine {
							t.Fatalf("%q: text %q next %d, want %q next %d", text, a.Text, a.nextLine, b.Text, b.nextLine)
						}
					}
					if r.ResumeIndex < 0 {
						break
					}
					offset += r.ResumeIndex
				}
			}
		}
	}
	t.Logf("%d lines, %d justified from the kept glyphs, %d without a kept line", lines, derived, rebuilt)
	if derived < lines/20 {
		t.Errorf("only %d of %d lines justified from the kept glyphs", derived, lines)
	}
}

// A layout only uses the line kept for its own style, and a layout whose
// text changes drops it.
func TestKeptLineStaysWithItsTextAndStyle(t *testing.T) {
	ctx := newShapingContext(t)
	style := shapingStyle()
	w := 200.0
	text := "Dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor."
	r := SplitLineKeeping(ctx, text, 0, style, &w, 0, true, false)
	if r.Layout.kept == nil {
		t.Fatal("the layout kept no line")
	}
	l := *r.Layout
	l.Reactivate(shapingStyle())
	if l.kept != nil {
		t.Error("a layout reactivated in another style kept its line")
	}
	l = *r.Layout
	l.SetText("another text")
	if l.kept != nil {
		t.Error("a layout with another text kept its line")
	}
	l = *r.Layout
	l.Reactivate(style)
	if l.kept == nil || !l.built || l.textBuffers != nil {
		t.Error("a layout reactivated in its style did not use its line")
	}
}
