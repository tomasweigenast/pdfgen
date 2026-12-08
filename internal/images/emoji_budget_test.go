package images

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// countingSVG counts its drawings.
type countingSVG struct {
	Image
	draws *int
}

func (c countingSVG) Draw(*stream.Stream, float64, float64, string) { *c.draws++ }

// An SVG color glyph is parsed for each occurrence, so its size is charged
// to the budget of the document even when its drawing is small, and the
// occurrences past the budget are neither parsed nor drawn.
func TestDrawEmojisChargesTheParsingOfSVGGlyphs(t *testing.T) {
	decode := decodeSVG
	t.Cleanup(func() { decodeSVG = decode })
	decodes, draws := 0, 0
	decodeSVG = func([]byte, string, SVGEnv) (Image, error) {
		decodes++
		return countingSVG{draws: &draws}, nil
	}

	doc := bytes.Repeat([]byte(" "), 1000*stream.DocumentBytesPerNode)
	emojis := make([]stream.Emoji, 10)
	for i := range emojis {
		emojis[i] = stream.Emoji{ID: "glyph", SVG: doc, A: 1, D: 1}
	}
	s := stream.New(stream.NewResources(nil), stream.Options{Logger: slog.New(slog.DiscardHandler)})
	s.ChargeNodes(stream.MaxDrawnNodes - 3500)
	DrawEmojis(s, 16, 0, 10, 8, "auto", emojis)
	if decodes != 3 || draws != 3 {
		t.Fatalf("%d glyphs parsed and %d drawn, want 3 within the budget", decodes, draws)
	}
}
