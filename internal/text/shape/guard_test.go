package shape

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/logging"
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
	for i, want := range []int{0, 1, 3} {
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
