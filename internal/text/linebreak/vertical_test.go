package linebreak

import (
	"os"
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// newVerticalContext returns a context whose only font is a vertical test
// font (testdata/resources/vertical), registered as "vertical".
func newVerticalContext(t testing.TB, file string) *Context {
	t.Helper()
	fc := fonts.NewFontConfiguration(fonts.WithoutSystemFonts())
	rule := fonts.FontFaceRule{Family: "vertical", Src: []fonts.Source{{Value: "vertical/" + file}}}
	fetch := func(name string) ([]byte, error) { return os.ReadFile(testutil.ResourcePath(t, name)) }
	if err := fc.AddFontFace(rule, fetch); err != nil {
		t.Fatalf("AddFontFace: %v", err)
	}
	return NewContext(fc)
}

func verticalStyle(orientation string) *Style {
	s := NewStyle(10, "vertical")
	s.WritingMode, s.TextOrientation = "vertical-rl", orientation
	return s
}

type runSummary struct {
	text        string
	orientation shape.Orientation
	width       int
}

func summarize(line *Line, text string) []runSummary {
	var out []runSummary
	for _, r := range line.Runs {
		out = append(out, runSummary{text[r.Start:r.End], r.Orientation, r.Width()})
	}
	return out
}

// In vertical text, runs are split by orientation and their widths are their
// lengths along the line: vertical advances for upright runs, horizontal
// ones for sideways runs.
func TestVerticalLineRuns(t *testing.T) {
	ctx := newVerticalContext(t, "verttt.ttf")
	const text = "あ、ーAB"
	for _, c := range []struct {
		orientation string
		want        []runSummary
	}{
		{"mixed", []runSummary{
			{"あ、ー", shape.Upright, 3 * 10240},
			{"AB", shape.Sideways, 2 * 6144},
		}},
		// Upright A and B advance by their vertical advances, 800 and 700.
		{"upright", []runSummary{
			{"あ、ー", shape.Upright, 3 * 10240},
			{"AB", shape.Upright, 8192 + 7168},
		}},
	} {
		lay := NewLayout(ctx, text, verticalStyle(c.orientation), nil, 0)
		if got := summarize(lay.FirstLine(), lay.Text); !slices.Equal(got, c.want) {
			t.Errorf("%s: runs = %+v, want %+v", c.orientation, got, c.want)
		}
	}
}

// Lines of vertical text wrap at their length along the line.
func TestVerticalLineWraps(t *testing.T) {
	ctx := newVerticalContext(t, "verttt.ttf")
	// Five ideographs are 50 px long; 35 px hold three.
	lay := NewLayout(ctx, "漢漢漢漢漢", verticalStyle("mixed"), width(35), 0)
	line := lay.FirstLine()
	if got := lay.Text[line.Start : line.Start+line.Length]; got != "漢漢漢" {
		t.Errorf("first line = %q, want three ideographs", got)
	}
}

// Horizontal text gets no orientation.
func TestHorizontalLineHasNoOrientation(t *testing.T) {
	ctx := newVerticalContext(t, "verttt.ttf")
	lay := NewLayout(ctx, "あ、AB", NewStyle(10, "vertical"), nil, 0)
	for _, r := range lay.FirstLine().Runs {
		if r.Orientation != shape.Horizontal {
			t.Errorf("run %q has orientation %d, want horizontal", lay.Text[r.Start:r.End], r.Orientation)
		}
	}
}

// With text-orientation: upright, right-to-left characters are set left to
// right, from top to bottom.
func TestVerticalUprightIgnoresBidi(t *testing.T) {
	ctx := newVerticalContext(t, "verttt.ttf")
	lay := NewLayout(ctx, "AאB", verticalStyle("upright"), nil, 0)
	for _, r := range lay.FirstLine().Runs {
		if r.RTL() {
			t.Errorf("run %q is right to left", lay.Text[r.Start:r.End])
		}
	}
}

// The ellipsis of a vertical line is shaped for its orientation.
func TestVerticalEllipsis(t *testing.T) {
	ctx := newVerticalContext(t, "verttt.ttf")
	style := verticalStyle("mixed")
	lay := NewLayout(ctx, "", style, nil, 0)
	run := lay.ellipsisRun(nil, &Line{})
	// The font has no "…": three full stops, which are sideways.
	if run.Ellipsis != "..." || run.Orientation != shape.Sideways {
		t.Errorf("ellipsis = %q with orientation %d, want sideways full stops", run.Ellipsis, run.Orientation)
	}
	style.TextOrientation = "upright"
	if run := lay.ellipsisRun(nil, &Line{}); run.Orientation != shape.Upright {
		t.Errorf("upright ellipsis has orientation %d", run.Orientation)
	}
}
