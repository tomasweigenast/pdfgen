package shape

import (
	"math"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

type panicShaper struct {
	msg   any
	calls int
}

func (p *panicShaper) Shape(Run) []Glyph {
	p.calls++
	panic(p.msg)
}

func TestGuardTurnsAPanicIntoNotdefGlyphs(t *testing.T) {
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()

	g := Guard(&panicShaper{msg: "boom"})
	text := []rune("aé日")
	glyphs := g.Shape(Run{Text: text, Start: 0, End: len(text), Face: face, Size: 16})
	if len(glyphs) != 3 {
		t.Fatalf("got %d glyphs, want 3", len(glyphs))
	}
	for i, want := range []int32{0, 1, 3} {
		if !glyphs[i].Missing() || glyphs[i].Cluster != want {
			t.Errorf("glyph %d = %+v, want .notdef in cluster %d", i, glyphs[i], want)
		}
		if glyphs[i].XAdvance <= 0 {
			t.Errorf("glyph %d has advance %d", i, glyphs[i].XAdvance)
		}
	}
	if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "boom") {
		t.Errorf("warnings = %q, want one mentioning the panic", w)
	}
}

func TestGuardHyphenAndUpright(t *testing.T) {
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()

	g := Guard(&panicShaper{msg: "x"})
	text := []rune("ab")
	glyphs := g.Shape(Run{Text: text, Start: 0, End: 2, Face: face, Size: 16, Hyphen: true})
	if len(glyphs) != 3 || glyphs[2].Cluster != 1 || !glyphs[2].Missing() {
		t.Errorf("hyphen glyphs = %+v", glyphs)
	}
	up := g.Shape(Run{Text: text, Start: 0, End: 2, Face: face, Size: 16, Orientation: Upright})
	if len(up) != 2 || up[0].XAdvance != 16*1024 {
		t.Errorf("upright glyphs = %+v", up)
	}
}

func TestGuardWarnsOncePerFaceAndReason(t *testing.T) {
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()

	p := &panicShaper{msg: "same"}
	g := Guard(p)
	text := []rune("abc")
	for i := range 5 {
		g.Shape(Run{Text: text, Start: i % 2, End: 3, Face: face, Size: 16})
	}
	if p.calls != 5 {
		t.Errorf("shaper called %d times", p.calls)
	}
	if w := c.Warnings(); len(w) != 1 {
		t.Errorf("warnings = %q, want 1", w)
	}
	p.msg = "other"
	g.Shape(Run{Text: text, Start: 0, End: 3, Face: face, Size: 16})
	if w := c.Warnings(); len(w) != 2 {
		t.Errorf("warnings = %q, want 2 after a new reason", w)
	}
}

func TestGuardPassesThroughWithoutPanic(t *testing.T) {
	eachShaper(t, func(t *testing.T, s Shaper) {
		face := testFace(t)
		text := []rune("hello")
		r := Run{Text: text, Start: 0, End: 5, Face: face, Size: 16}
		got, want := Guard(s).Shape(r), s.Shape(r)
		if len(got) != len(want) || got[0] != want[0] {
			t.Errorf("guard changed the glyphs: %v vs %v", got, want)
		}
	})
}

func TestCacheOverGuardKeepsNotdefRun(t *testing.T) {
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()
	p := &panicShaper{msg: "boom"}
	cache := NewCache(Guard(p))
	r := Run{Text: []rune("abc"), Start: 0, End: 3, Face: face, Size: 16}
	cache.Shape(r)
	cache.Shape(r)
	if p.calls != 1 {
		t.Errorf("shaper called %d times, want 1", p.calls)
	}
}

type failingBatchShaper struct{}

func (failingBatchShaper) Shape(r Run) []Glyph {
	if r.Start != 0 {
		panic("invalid run")
	}
	return GoText{}.Shape(r)
}

func (failingBatchShaper) ShapeBatch([]Run, [][]Glyph) {
	panic("invalid batch")
}

func TestGuardIsolatesPanicsInBatches(t *testing.T) {
	capture := logging.StartCapture()
	defer capture.Close()

	text := []rune("ab")
	face := testFace(t)
	runs := []Run{
		{Text: text, End: 1, Face: face, Size: 16},
		{Text: text, Start: 1, End: 2, Face: face, Size: 16},
	}
	var out [2][]Glyph
	ShapeBatch(Guard(failingBatchShaper{}), runs, out[:])
	want := GoText{}.Shape(runs[0])
	if len(want) != 1 || len(out[0]) != 1 || out[0][0] != want[0] {
		t.Errorf("first run: got %v, want %v", out[0], want)
	}
	if len(out[1]) != 1 || !out[1][0].Missing() {
		t.Errorf("failed run: got %v, want .notdef", out[1])
	}
	if warnings := capture.Warnings(); len(warnings) != 1 || !strings.Contains(warnings[0], "invalid run") {
		t.Errorf("warnings = %q, want one for the invalid run", warnings)
	}
}

// Byte offsets past 2 GiB give the last cluster that fits, never a negative
// one.
func TestClusterOffsetSaturates(t *testing.T) {
	for _, tc := range []struct {
		in   int
		want int32
	}{{0, 0}, {7, 7}, {math.MaxInt32, math.MaxInt32}, {math.MaxInt, math.MaxInt32}} {
		if got := clusterOffset(tc.in); got != tc.want {
			t.Errorf("clusterOffset(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

// A batch is cut before the run that would take its text over the limit,
// and always holds at least one run.
func TestBatchLength(t *testing.T) {
	text := []rune("abcdefghijklmnopqrstuvwxyz")
	run := func(n int) Run { return Run{Text: text, End: n, Face: &fonts.Face{}} }
	size := func(n int) int { return (n + 2*contextLength + 1) * 4 }
	runs := []Run{run(2), run(3), {}, run(4)}
	for _, tc := range []struct{ limit, want int }{
		{size(2) + size(3) + size(4), 4},
		{size(2) + size(3), 3},
		{size(2) + size(3) - 1, 1},
		{1, 1},
	} {
		if got := batchLength(runs, tc.limit); got != tc.want {
			t.Errorf("batchLength(limit %d) = %d, want %d", tc.limit, got, tc.want)
		}
	}
}
