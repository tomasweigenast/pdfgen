package draw

import (
	"log/slog"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

func budgetStream(left int) *stream.Stream {
	s := stream.New(stream.NewResources(nil), stream.Options{Logger: slog.New(slog.DiscardHandler)})
	s.ChargeNodes(stream.MaxDrawnNodes - left)
	return s
}

// A blurred shadow writes gradients and soft masks for each side and
// corner, tens of kilobytes, and was drawn for every element given one:
// a rule and a few kilobytes of elements made gigabytes. Shadows are charged
// to the budget of the document and left out past it.
func TestShadowsAreChargedToTheDocumentBudget(t *testing.T) {
	b := boxes.RoundedBox{Rect: boxes.Rect{Width: 10, Height: 10}}
	red := syntax.Color{Space: syntax.SRGB, Coordinates: []float64{1, 0, 0}, Alpha: 1}
	blurred := boxShadow{blur: 4, color: red, rendering: "auto"}
	sharp := boxShadow{tx: 1, color: red, rendering: "auto"}

	s := budgetStream(shadowNodes + blurShadowNodes + 1)
	sharp.paint(s, b)
	drawn := len(s.Bytes())
	if drawn == 0 {
		t.Fatal("sharp shadow within the budget left out")
	}
	blurred.paint(s, b)
	if len(s.Bytes()) == drawn || !s.NodesLeft() {
		t.Fatal("blurred shadow within the budget left out")
	}
	drawn = len(s.Bytes())
	blurred.paint(s, b)
	sharp.paint(s, b)
	if len(s.Bytes()) != drawn || s.NodesLeft() {
		t.Fatal("shadows drawn past the budget")
	}
}

// A side cut into dots or dashes is a clipped path per dash, a few hundred
// bytes each; past the budget of the document the side is drawn solid, as
// sides with too many dashes already are.
func TestDashedSidesAreChargedToTheDocumentBudget(t *testing.T) {
	border := boxes.Rect{Width: 1000, Height: 10}
	widths := [4]float64{1, 1, 1, 1}
	dots := dashCount("dotted", 1, 1000)
	if dots != 500 {
		t.Fatalf("%d dots on a side of 1000 px, want 500", dots)
	}
	segment := func(s *stream.Stream) string {
		start := len(s.Bytes())
		clipBorderSegment(s, "dotted", "top", border, widths, [4]boxes.Radius{})
		return string(s.Bytes()[start:])
	}
	s := budgetStream(dashNodes*dots + 10)
	dotted := segment(s)
	solid := segment(s)
	// Each dot is a path of its own; the solid side is the segment alone.
	if len(dotted) < 20*len(solid) {
		t.Fatalf("side within the budget is %d bytes and past it %d, want dots then a solid side", len(dotted), len(solid))
	}
	if s.NodesLeft() {
		t.Fatal("budget not exhausted")
	}
}
