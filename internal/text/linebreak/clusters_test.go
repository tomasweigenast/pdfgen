package linebreak

import (
	"reflect"
	"testing"
)

func graphemeSpans(t *testing.T, text string, mutate func(*Style)) []Span {
	t.Helper()
	style := testStyle()
	if mutate != nil {
		mutate(style)
	}
	line := NewLayout(newTestContext(t), text, style, nil, 0).FirstLine()
	if line == nil {
		t.Fatal("no line")
	}
	return line.GraphemeSpans()
}

func TestGraphemeSpans(t *testing.T) {
	got := graphemeSpans(t, "ab c", nil)
	// Every glyph of the test font is one em wide: 16 px.
	want := []Span{{0, 1, 0, 16, false}, {1, 2, 16, 16, false}, {2, 3, 32, 16, false}, {3, 4, 48, 16, false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("spans = %+v, want %+v", got, want)
	}
}

func TestGraphemeSpansCountLetterSpacing(t *testing.T) {
	got := graphemeSpans(t, "ab", func(s *Style) { s.LetterSpacing = 4 })
	if len(got) != 2 || got[0].Width <= 16 || got[1].X != got[0].Width {
		t.Errorf("spans = %+v, want two adjacent ones wider than the 16 px glyphs", got)
	}
}

// A base character and the marks that combine with it are one span, whether
// or not the font has a glyph for each.
func TestGraphemeSpansMergeCombiningMarks(t *testing.T) {
	got := graphemeSpans(t, "éa", nil)
	if len(got) != 2 {
		t.Fatalf("spans = %+v, want 2", got)
	}
	if got[0].Start != 0 || got[0].End != 3 || got[1].Start != 3 || got[1].End != 4 {
		t.Errorf("byte ranges = %+v, want [0,3) and [3,4)", got)
	}
	if got[0].X != 0 || got[1].X < got[0].Width {
		t.Errorf("spans overlap: %+v", got)
	}
}

func TestGraphemeSpansOfEmptyAndInvisibleText(t *testing.T) {
	if got := graphemeSpans(t, "", nil); len(got) != 0 {
		t.Errorf("spans of empty text = %+v", got)
	}
}

// Tabs are not drawn, so they have no span, but they still move what follows.
func TestGraphemeSpansSkipTabs(t *testing.T) {
	got := graphemeSpans(t, "a\tb", nil)
	// The tab advances to the next tab stop, eight ems in.
	want := []Span{{0, 1, 0, 16, false}, {2, 3, 128, 16, false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("spans = %+v, want %+v", got, want)
	}
}

// An inserted ellipsis is not a cluster of the text, so it has no span.
func TestGraphemeSpansSkipInsertedEllipsis(t *testing.T) {
	l := layoutOf(t, newTestContext(t), testStyle(), "abcde", -1)
	l.EllipsizeEnd(56)
	got := l.FirstLine().GraphemeSpans()
	want := []Span{{0, 1, 0, 16, false}, {1, 2, 16, 16, false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("spans = %+v, want %+v", got, want)
	}
}

// A right-to-left line sets its first logical cluster at the right: the spans
// keep the logical byte ranges and give each cluster its visual position.
func TestGraphemeSpansOfRightToLeftText(t *testing.T) {
	style := testStyle()
	style.Direction = "rtl"
	line := NewLayout(newTestContext(t), "אב", style, nil, 0).FirstLine()
	got := line.GraphemeSpans()
	if len(got) != 2 {
		t.Fatalf("spans = %+v, want 2", got)
	}
	if got[0].Start != 0 || got[0].End != 2 || got[1].Start != 2 || got[1].End != 4 {
		t.Errorf("byte ranges = %+v, want [0,2) and [2,4)", got)
	}
	if got[0].X != 16 || got[1].X != 0 {
		t.Errorf("x positions = %v and %v, want the first cluster at 16 and the last at 0", got[0].X, got[1].X)
	}
	if got[0].Width != 16 || got[1].Width != 16 {
		t.Errorf("widths = %v and %v, want 16", got[0].Width, got[1].Width)
	}
}

// Marks of a layout derived from another one use its fonts.
func TestDeriveSharesTheFonts(t *testing.T) {
	ctx := newTestContext(t)
	base := NewLayout(ctx, "ab", testStyle(), nil, 0)
	style := *base.Style
	style.Font.Size = 8
	line := base.Derive("c", &style).FirstLine()
	if line == nil || line.Width() != 8*1024 {
		t.Errorf("width of the derived line = %v, want 8 px", line.Width())
	}
}
