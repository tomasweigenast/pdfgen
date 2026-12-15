package linebreak

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

type panickingShaper struct{}

func (panickingShaper) Shape(shape.Run) []shape.Glyph { panic("shaper bug") }

func TestLayoutSurvivesAPanicWhileShaping(t *testing.T) {
	c := logging.StartCapture()
	defer c.Close()

	ctx := newTestContext(t)
	ctx.Shaper = shape.NewCache(shape.Guard(panickingShaper{}))
	l := layoutOf(t, ctx, testStyle(), "abc def abc", 80)
	line, rest := l.FirstLineAndRemainder()
	if rest <= 0 {
		t.Errorf("remainder = %d, want the text broken in several lines", rest)
	}
	if w, _ := LineSize(line, l.Style); w <= 0 {
		t.Errorf("first line width = %v, want the .notdef advances", w)
	}
	w := c.Warnings()
	if len(w) != 1 || !strings.Contains(w[0], "shaper bug") {
		t.Errorf("warnings = %q, want exactly one", w)
	}
}

func TestShapingWarningGoesToTheLoggerOfTheRendering(t *testing.T) {
	global := logging.StartCapture()
	defer global.Close()

	var buf bytes.Buffer
	ctx := newTestContext(t)
	fc := ctx.Fonts
	fc.SetLogger(slog.New(slog.NewTextHandler(&buf, nil)))
	ctx = NewContextShaper(fc, panickingShaper{})
	l := layoutOf(t, ctx, testStyle(), "abc def abc", 80)
	l.FirstLineAndRemainder()
	if n := strings.Count(buf.String(), "shaper bug"); n != 1 {
		t.Errorf("the logger of the rendering got %d warnings (%q), want 1", n, buf.String())
	}
	if w := global.Warnings(); len(w) != 0 {
		t.Errorf("the global logger got %q, want none", w)
	}
}
