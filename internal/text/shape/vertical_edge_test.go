package shape

import (
	"slices"
	"testing"
)

// Vertical_Orientation of Unicode (UAX #50) covers a few ranges; every other
// character is rotated. The boundaries of those ranges decide between upright
// and sideways glyphs.
func TestVerticalOrientationBoundaries(t *testing.T) {
	for _, c := range []struct {
		r    rune
		want verticalOrientation
	}{
		{0x00a6, voR}, {0x00a7, voU}, {0x00a8, voR}, {0x00a9, voU},
		{0x00f7, voU}, {0x00f8, voR},
		{0x2016, voU}, {0x2017, voR}, {0x2018, voTr}, {0x201a, voR},
		{0x2020, voU}, {0x2022, voR},
		{0x3000, voU}, {0x3001, voTu}, {0x3003, voU}, {0x300a, voTr},
		{0xff08, voTr}, {0xff0c, voTu},
		{0x1f1e6, voU}, {0x1f600, voU},
		{0x2fffd, voU}, {0x2fffe, voR}, {0x10fffd, voU}, {0x10fffe, voR},
	} {
		if got := lookupVerticalOrientation(c.r); got != c.want {
			t.Errorf("Vertical_Orientation of %U = %d, want %d", c.r, got, c.want)
		}
	}
}

// A combining mark, a joiner, a variation selector or a skin tone belongs to
// the cluster of the character before it, so it keeps its orientation even
// when it would have another one on its own.
func TestOrientKeepsClusters(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := verticalFace(t, "verttt.ttf")
		up := func(start, end int) Segment { return Segment{Start: start, End: end, Orientation: Upright} }
		side := func(start, end int) Segment { return Segment{Start: start, End: end, Orientation: Sideways} }
		for _, c := range []struct {
			name, text string
			want       []Segment
		}{
			{"combining mark", "あ\u0301", []Segment{up(0, 2)}},
			{"variation selector", "あ\uFE0F", []Segment{up(0, 2)}},
			{"joiner", "\U0001F469\u200D\U0001F469", []Segment{up(0, 3)}},
			{"skin tone", "\U0001F44B\U0001F3FD", []Segment{up(0, 2)}},
			{"cluster then Latin", "あ\u0301A", []Segment{up(0, 2), side(2, 3)}},
		} {
			got := orient(s, face, c.text, false)
			if !slices.EqualFunc(got, c.want, sameSegment) {
				t.Errorf("%s: segments = %+v, want %+v", c.name, got, c.want)
			}
		}
	})
}

// Without a face nothing can have a vertical form, so Transformed characters
// are sideways; Upright ones stay upright.
func TestOrientWithoutFace(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		up := func(start, end int) Segment { return Segment{Start: start, End: end, Orientation: Upright} }
		side := func(start, end int) Segment { return Segment{Start: start, End: end, Orientation: Sideways} }
		got := orient(s, nil, "、「", false)
		if want := []Segment{up(0, 1), side(1, 2)}; !slices.EqualFunc(got, want, sameSegment) {
			t.Errorf("segments = %+v, want %+v", got, want)
		}
		if got := orient(s, nil, "「A", true); len(got) != 1 || got[0].Orientation != Upright {
			t.Errorf("upright segments = %+v, want one upright segment", got)
		}
	})
}

// Runs that cannot be split have no segments, and the segments of a sub-run
// keep its bounds.
func TestOrientBounds(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := verticalFace(t, "verttt.ttf")
		text := []rune("AあA")
		if got := Orient(s, Run{Text: text, Start: 1, End: 1, Face: face, Size: 10}, false); got != nil {
			t.Errorf("Orient of an empty run = %+v, want nil", got)
		}
		if got := Orient(s, Run{Text: text, Start: 1, End: len(text) + 1, Face: face, Size: 10}, false); got != nil {
			t.Errorf("Orient past the end = %+v, want nil", got)
		}
		got := Orient(s, Run{Text: text, Start: 1, End: 2, Face: face, Size: 10}, false)
		if want := []Segment{{Start: 1, End: 2, Orientation: Upright}}; !slices.EqualFunc(got, want, sameSegment) {
			t.Errorf("segments of a sub-run = %+v, want %+v", got, want)
		}
		got = Orient(s, Run{Text: text, Start: 1, End: 2, Face: face, Size: 10}, true)
		if want := []Segment{{Start: 1, End: 2, Orientation: Upright}}; !slices.EqualFunc(got, want, sameSegment) {
			t.Errorf("upright segments of a sub-run = %+v, want %+v", got, want)
		}
	})
}

func sameSegment(a, b Segment) bool {
	return a.Start == b.Start && a.End == b.End && a.Orientation == b.Orientation &&
		slices.Equal(a.Features, b.Features)
}
