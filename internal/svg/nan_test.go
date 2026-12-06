package svg

import (
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
)

// The minimum and maximum of two values keep the first one unless the
// second is strictly smaller, or larger: a NaN second value is ignored.

func TestLineBoundingBoxIgnoresNaNSecondPoint(t *testing.T) {
	doc, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><line x1="10" y1="20" x2="nan" y2="nan"/></svg>`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	doc.setSVGSize(doc.tree, 100, 100)
	got := boundingBoxLine(doc, doc.tree.Children()[0], 12)
	if got != (BoundingBox{10, 20, 0, 0}) {
		t.Errorf("box = %v", got)
	}
}

func TestRadialGradientSpreadWithNaNSize(t *testing.T) {
	colors := []syntax.Color{syntax.NewColor("srgb", []float64{0, 0, 0}, 1), syntax.NewColor("srgb", []float64{1, 0, 0}, 1)}
	positions, _, _ := spreadRadialGradient("reflect", []float64{0, 1}, colors,
		50, 50, 0, 50, 50, 10, math.NaN(), math.NaN(), matrix.New(1, 0, 0, 1, 0, 0))
	if len(positions) == 0 {
		t.Error("no positions")
	}
}

func TestArcBoundingBoxIgnoresNaNStartPoint(t *testing.T) {
	x, y, w, h := ellipticalArcBoundingBox(math.NaN(), math.NaN(), 0, 5, 0, false, false, 10, 20)
	if x != 10 || y != 20 || !math.IsNaN(w) || !math.IsNaN(h) {
		t.Errorf("box = %v %v %v %v", x, y, w, h)
	}
}
