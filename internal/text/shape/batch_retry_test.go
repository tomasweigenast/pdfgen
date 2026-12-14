package shape

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// failOn makes the native shaping fail for every call that holds a run
// whose text has the marker.
func failOn(marker string) func(*harfbuzz.Shaper, []*harfbuzz.Font, []harfbuzz.Run, []harfbuzz.Glyph, []int) (int, error) {
	return func(s *harfbuzz.Shaper, f []*harfbuzz.Font, r []harfbuzz.Run, dst []harfbuzz.Glyph, counts []int) (int, error) {
		for _, run := range r {
			if strings.Contains(run.Text[run.Offset:run.Offset+run.Length], marker) {
				return 0, harfbuzz.ErrNative
			}
		}
		return s.ShapeEach(f, r, dst, counts)
	}
}

func TestBatchErrorFallsBackOnlyForTheFailingRun(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()

	h := NewHarfBuzz(HarfBuzzLimits{})
	fail := failOn("Q")
	shortBuffer := false
	h.cache.shapeEachHook = func(s *harfbuzz.Shaper, fonts []*harfbuzz.Font, runs []harfbuzz.Run, dst []harfbuzz.Glyph, counts []int) (int, error) {
		if len(runs) == 1 && runs[0].Offset == 5 && !shortBuffer {
			shortBuffer = true
			return len(dst) + 1, harfbuzz.ErrShortBuffer
		}
		return fail(s, fonts, runs, dst, counts)
	}
	text := []rune("ab Q cd")
	runs := []Run{
		{Text: text, Start: 0, End: 2, Face: face, Size: 16},
		{Text: text, Start: 3, End: 4, Face: face, Size: 16},
		{Text: text, Start: 5, End: 5, Face: face, Size: 16},
		{Text: text, Start: 5, End: 7, Face: face, Size: 16},
	}
	var out [4][]Glyph
	ShapeBatch(Guard(h), runs, out[:])

	if !shortBuffer {
		t.Error("the last run was never retried individually")
	}
	if len(out[2]) != 0 {
		t.Errorf("empty run = %v, want no glyphs", out[2])
	}
	plain := NewHarfBuzz(HarfBuzzLimits{})
	for _, i := range []int{0, 3} {
		want := plain.Shape(runs[i])
		if !slices.Equal(out[i], want) {
			t.Errorf("run %d = %v, want the HarfBuzz glyphs %v", i, out[i], want)
		}
	}
	want := GoText{}.Shape(runs[1])
	if !slices.Equal(out[1], want) {
		t.Errorf("failing run = %v, want the GoText glyphs %v", out[1], want)
	}
	w := c.Warnings()
	if len(w) != 1 || !strings.Contains(w[0], `"Q"`) || !strings.Contains(w[0], "3:4") {
		t.Errorf("warnings = %q, want one naming the run", w)
	}
}

func TestBatchRetryCostsNothingWhenItSucceeds(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	h := NewHarfBuzz(HarfBuzzLimits{})
	text := []rune("ab cd ef")
	runs := []Run{
		{Text: text, Start: 0, End: 2, Face: face, Size: 16},
		{Text: text, Start: 3, End: 5, Face: face, Size: 16},
		{Text: text, Start: 6, End: 8, Face: face, Size: 16},
	}
	var out [3][]Glyph
	calls := 0
	h.cache.shapeEachHook = func(s *harfbuzz.Shaper, f []*harfbuzz.Font, r []harfbuzz.Run, dst []harfbuzz.Glyph, counts []int) (int, error) {
		calls++
		return s.ShapeEach(f, r, dst, counts)
	}
	ShapeBatch(Guard(h), runs, out[:])
	if calls != 1 {
		t.Errorf("a batch that succeeds made %d native calls, want 1", calls)
	}
}

func TestBatchRetryReportsAFailureOfALoneRun(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()
	h := NewHarfBuzz(HarfBuzzLimits{})
	h.cache.shapeEachHook = func(*harfbuzz.Shaper, []*harfbuzz.Font, []harfbuzz.Run, []harfbuzz.Glyph, []int) (int, error) {
		return 0, errors.New("native failure")
	}
	r := Run{Text: []rune("abc"), End: 3, Face: face, Size: 16}
	glyphs := Guard(h).Shape(r)
	want := GoText{}.Shape(r)
	if len(glyphs) != len(want) || glyphs[0] != want[0] {
		t.Errorf("glyphs = %v, want %v", glyphs, want)
	}
	if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "native failure") {
		t.Errorf("warnings = %q, want one", w)
	}
}

func TestBatchErrorNamesEveryFailingRun(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()

	h := NewHarfBuzz(HarfBuzzLimits{})
	h.cache.shapeEachHook = failOn("Q")
	text := []rune("Q ab Q")
	runs := []Run{
		{Text: text, Start: 0, End: 1, Face: face, Size: 16},
		{Text: text, Start: 2, End: 4, Face: face, Size: 16},
		{Text: text, Start: 5, End: 6, Face: face, Size: 16},
	}
	var out [3][]Glyph
	ShapeBatch(Guard(h), runs, out[:])
	w := c.Warnings()
	if len(w) != 2 || !strings.Contains(w[0], "0:1") || !strings.Contains(w[1], "5:6") {
		t.Errorf("warnings = %q, want one for each failing run", w)
	}
}

func TestFailedFallbackWarnsOnceAndKeepsTheOtherRuns(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()
	old := goTextShape
	defer func() { goTextShape = old }()
	goTextShape = func(Run) []Glyph { panic("gotext bug") }

	h := NewHarfBuzz(HarfBuzzLimits{})
	calls := 0
	hook := failOn("Q")
	h.cache.shapeEachHook = func(s *harfbuzz.Shaper, f []*harfbuzz.Font, r []harfbuzz.Run, dst []harfbuzz.Glyph, counts []int) (int, error) {
		calls++
		return hook(s, f, r, dst, counts)
	}
	text := []rune("ab Q cd")
	runs := []Run{
		{Text: text, Start: 0, End: 2, Face: face, Size: 16},
		{Text: text, Start: 3, End: 4, Face: face, Size: 16},
		{Text: text, Start: 5, End: 7, Face: face, Size: 16},
	}
	var out [3][]Glyph
	ShapeBatch(Guard(h), runs, out[:])
	if len(out[1]) != 1 || !out[1][0].Missing() || !out[1][0].Failed() {
		t.Errorf("failed run = %v, want .notdef", out[1])
	}
	if out[0][0].Missing() || out[2][0].Missing() {
		t.Errorf("healthy runs lost their glyphs: %v %v", out[0], out[2])
	}
	if calls != 4 { // the batch, then one call for each run
		t.Errorf("%d native calls, want 4: the healthy runs must not be shaped again", calls)
	}
	if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "gotext bug") {
		t.Errorf("warnings = %q, want one", w)
	}
}

func TestFallbacksOnOneFaceRunConcurrently(t *testing.T) {
	needHarfBuzz(t)
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()
	text := []rune("Q")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h := NewHarfBuzz(HarfBuzzLimits{})
			h.cache.shapeEachHook = failOn("Q")
			for range 20 {
				h.Shape(Run{Text: text, End: 1, Face: face, Size: 16})
			}
		}()
	}
	wg.Wait()
}

func TestGuardTellsRunsWithTheSameExcerptApart(t *testing.T) {
	face := testFace(t)
	c := logging.StartCapture()
	defer c.Close()
	g := Guard(&panicShaper{}).(*guard)
	long := strings.Repeat("a", 40)
	a, b := []rune(long+"x"), []rune(long+"y")
	err := errors.New("native failure")
	g.reportRun(Run{Text: a, End: len(a), Face: face}, err)
	g.reportRun(Run{Text: b, End: len(b), Face: face}, err)
	if w := c.Warnings(); len(w) != 2 {
		t.Errorf("warnings = %q, want one for each run", w)
	}
}
