package linebreak

import "testing"

// A lone space with word-spacing gets a zero-width space from SetText that
// is not in the text: the segments must stay inside the text.
func TestMinContentWidthsSingleSpaceWithWordSpacing(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	style.WordSpacing = 3
	widths, ok := MinContentWidths(ctx, &WordWidths{}, " ", style, 0)
	if !ok || len(widths) != 1 {
		t.Fatalf("MinContentWidths = %v, %v; want one width", widths, ok)
	}
}
