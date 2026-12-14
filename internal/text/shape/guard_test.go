package shape

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strings"
	"testing"
	"unsafe"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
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

func TestGuardKeysOnACoarseReason(t *testing.T) {
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()

	g := Guard(&panicShaper{}).(*guard)
	text := []rune("abc")
	r := Run{Text: text, Start: 0, End: 3, Face: face, Size: 16}
	for i := range 20 {
		g.shaper.(*panicShaper).msg = fmt.Sprintf("index out of range [%d] with length %d", i+7, i)
		g.Shape(r)
	}
	if w := c.Warnings(); len(w) != 1 {
		t.Errorf("a reason that varies in its numbers warned %d times, want 1: %q", len(w), w)
	}
	if len(g.warned) != 1 {
		t.Errorf("warned holds %d keys, want 1", len(g.warned))
	}
}

func TestGuardBoundsItsMemoryOfWarnings(t *testing.T) {
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()

	p := &panicShaper{}
	g := Guard(p).(*guard)
	r := Run{Text: []rune("abc"), Start: 0, End: 3, Face: face, Size: 16}
	for i := range 4 * maxGuardWarnings {
		p.msg = strings.Repeat("x", i+1) + " failed"
		g.Shape(r)
	}
	if len(g.warned) > maxGuardWarnings {
		t.Errorf("warned holds %d keys, want at most %d", len(g.warned), maxGuardWarnings)
	}
	if w := c.Warnings(); len(w) > maxGuardWarnings+1 {
		t.Errorf("%d warnings, want at most %d", len(w), maxGuardWarnings+1)
	}
}

func TestGuardMarksItsGlyphsAsFailed(t *testing.T) {
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()

	text := []rune("ab")
	glyphs := Guard(&panicShaper{msg: "x"}).Shape(Run{Text: text, End: 2, Face: face, Size: 16, Hyphen: true})
	for i, g := range glyphs {
		if !g.Failed() || !g.Missing() {
			t.Errorf("glyph %d = %+v, want a failed .notdef", i, g)
		}
	}
	if (Glyph{}).Failed() {
		t.Error("the zero glyph is not failed")
	}
}

func TestGuardWarnsOnTheLoggerGiven(t *testing.T) {
	face := testFace(t)
	global := logging.StartCapture()
	defer global.Close()
	var buf bytes.Buffer
	own := slog.New(slog.NewTextHandler(&buf, nil))

	g := GuardWith(&panicShaper{msg: "boom"}, func() *slog.Logger { return own })
	g.Shape(Run{Text: []rune("ab"), End: 2, Face: face, Size: 16})
	if n := strings.Count(buf.String(), "boom"); n != 1 {
		t.Errorf("own logger got %d warnings (%q), want 1", n, buf.String())
	}
	if w := global.Warnings(); len(w) != 0 {
		t.Errorf("global logger got %q, want none", w)
	}
}

func TestClampNotdefAdvance(t *testing.T) {
	for _, tt := range []struct{ advance, units, want int32 }{
		{600, 1000, 600},
		{0, 1000, 500},
		{-40, 1000, 500},
		{0, 0, 0},
	} {
		if got := clampNotdefAdvance(tt.advance, tt.units); got != tt.want {
			t.Errorf("clampNotdefAdvance(%d, %d) = %d, want %d", tt.advance, tt.units, got, tt.want)
		}
	}
}

func TestGuardUsesHalfEmForZeroWidthNotdef(t *testing.T) {
	data, err := os.ReadFile(testutil.ResourcePath(t, "testfont.otf"))
	if err != nil {
		t.Fatal(err)
	}
	// The first long horizontal metric is the advance for glyph zero.
	tableCount := int(binary.BigEndian.Uint16(data[4:6]))
	for i := range tableCount {
		record := data[12+i*16 : 12+(i+1)*16]
		if string(record[:4]) == "hmtx" {
			offset := binary.BigEndian.Uint32(record[8:12])
			binary.BigEndian.PutUint16(data[offset:offset+2], 0)
			break
		}
	}
	face, err := fonts.NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	const size = 16
	if advance := face.HB(fonts.ToUnits(size)).GlyphHAdvance(0); advance != 0 {
		t.Fatalf("fixture .notdef advance = %d, want zero", advance)
	}
	capture := logging.StartCapture()
	defer capture.Close()
	run := Run{Text: []rune("ab"), End: 2, Face: face, Size: size}
	glyphs := Guard(&panicShaper{msg: "shaping failed"}).Shape(run)
	if len(glyphs) != 2 {
		t.Fatalf("got %d glyphs, want 2", len(glyphs))
	}
	for i, glyph := range glyphs {
		if want := fonts.ToUnits(size) / 2; !glyph.Missing() || glyph.XAdvance != want {
			t.Errorf("glyph %d = %+v, want .notdef with advance %d", i, glyph, want)
		}
	}
}

func TestGlyphSize(t *testing.T) {
	if n := unsafe.Sizeof(Glyph{}); n != 28 {
		t.Errorf("Glyph is %d bytes, want 28", n)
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
