package stream

import (
	"math"
	"testing"
)

func TestPageBoundsFollowTheCurrentSpace(t *testing.T) {
	page := New(NewResources(nil), Options{PageRectangle: [4]float64{-1, -2, 10, 20}})
	page.Transform(2, 0, 0, -2, 0, 40)
	if x, y, w, h := page.PageBounds(); x != -1 || y != -2 || w != 10 || h != 20 {
		t.Errorf("bounds before SetPageSpace = %v %v %v %v, want the page rectangle", x, y, w, h)
	}
	page.SetPageSpace()
	near := func(got, want [4]float64) bool {
		for i := range got {
			if math.Abs(got[i]-want[i]) > 1e-9 {
				return false
			}
		}
		return true
	}
	bounds := func(s *Stream) [4]float64 {
		x, y, w, h := s.PageBounds()
		return [4]float64{x, y, w, h}
	}
	if got := bounds(page); !near(got, [4]float64{-1, -2, 10, 20}) {
		t.Errorf("page bounds = %v, want the page rectangle", got)
	}

	// A group drawn in a translated and scaled space sees the page moved
	// and shrunk.
	page.Transform(2, 0, 0, 2, 100, 0)
	group := page.AddGroup(0, 0, 1, 1)
	if got := bounds(group); !near(got, [4]float64{-50.5, -1, 5, 10}) {
		t.Errorf("group bounds = %v", got)
	}
	// A rotation gives the bounding box of the rotated page.
	group.Transform(0, 1, -1, 0, 0, 0)
	if got := bounds(group); !near(got, [4]float64{-1, 45.5, 10, 5}) {
		t.Errorf("rotated group bounds = %v", got)
	}
	// A space that cannot be inverted falls back to the page rectangle.
	group.Transform(0, 0, 0, 0, 0, 0)
	if got := bounds(group); got != [4]float64{-1, -2, 10, 20} {
		t.Errorf("singular bounds = %v, want the page rectangle", got)
	}
}

func TestDepthCountsNestedGroupsAndPatterns(t *testing.T) {
	page := New(NewResources(nil), Options{})
	group := page.AddGroup(0, 0, 1, 1)
	nested := group.AddGroup(0, 0, 1, 1)
	pattern := nested.AddPattern(0, 0, 1, 1, 1, 1, page.CTM())
	for _, tt := range []struct {
		s    *Stream
		want int
	}{{page, 0}, {group, 1}, {nested, 2}, {pattern, 3}} {
		if got := tt.s.Depth(); got != tt.want {
			t.Errorf("depth = %d, want %d", got, tt.want)
		}
	}
}

// Marked content drawn in a group records the group, which is given its
// object once embedded.
func TestMarksRecordTheirForm(t *testing.T) {
	tags := &Tags{}
	page := New(NewResources(nil), Options{Tags: tags})
	group := page.AddGroup(0, 0, 1, 1)
	a, b := new(int), new(int)
	page.Marked(a, "P", func() {})
	group.Marked(b, "P", func() {})
	if m := tags.Lookup(a); len(m) != 1 || m[0].Form != nil {
		t.Errorf("page marks = %+v, want no form", m)
	}
	if m := tags.Lookup(b); len(m) != 1 || m[0].Form != group || m[0].MCID != 1 {
		t.Errorf("group marks = %+v, want the group and MCID 1", m)
	}
	if group.Ref().Num != 0 {
		t.Error("a group has an object before it is embedded")
	}
}
