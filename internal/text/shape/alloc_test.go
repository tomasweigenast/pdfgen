package shape

import "testing"

// Making a shape plan allocates far more than shaping a short run with it,
// and a document shapes the same faces with the same features over and over:
// the plans must be kept between runs.
func TestShapingReusesShapePlans(t *testing.T) {
	face := testFace(t)
	runes := []rune("Plans are kept")
	run := Run{Text: runes, End: len(runes), Face: face, Size: 16}
	var shaper GoText
	want := shaper.Shape(run)
	allocs := testing.AllocsPerRun(100, func() {
		if got := shaper.Shape(run); len(got) != len(want) {
			t.Fatalf("got %d glyphs, want %d", len(got), len(want))
		}
	})
	// About 5 allocations when plans are kept (10 with the race detector,
	// which drops pooled buffers), 45 when every run makes its plan.
	const maxAllocs = 20
	if allocs > maxAllocs {
		t.Errorf("shaping a run allocates %.1f times, want at most %d", allocs, maxAllocs)
	}
}
