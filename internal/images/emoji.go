package images

import (
	"context"
	"log/slog"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// DrawEmojis draws the color glyphs of a line of text whose baseline starts
// at (x, y) and whose font size is fontSize px. rendering is the computed
// image-rendering value, and baseline the distance from the top of the line
// box to its baseline.
func DrawEmojis(s *stream.Stream, fontSize, x, y, baseline float64, rendering string, emojis []stream.Emoji) {
	for _, e := range emojis {
		f := e.F
		if e.LineTop {
			f = -baseline
		}
		s.PushState()
		s.Transform(e.A, 0, 0, e.D, x+e.E, y+f)
		switch {
		case e.SVG != nil && !s.ChargeNodes(len(e.SVG)/stream.DocumentBytesPerNode):
			// The glyph is parsed for each occurrence. Reported once,
			// when the budget of the document runs out.
		case e.SVG != nil:
			// The document stands alone: it has no URL and no fonts.
			img, err := decodeSVG(e.SVG, "", SVGEnv{Context: context.Background(), Logger: s.Logger()})
			if err != nil {
				logging.Errorf(s.Logger(), "Failed to load the SVG glyph %s: %s", e.ID, err)
			} else {
				img.Draw(s, fontSize, fontSize, rendering)
			}
		default:
			(&emojiImage{emoji: e}).Draw(s, fontSize, fontSize, rendering)
		}
		s.PopState()
	}
}

// emojiImage is the PNG of a color glyph. It is decoded only when the
// document is written, and once however many times the glyph is drawn.
type emojiImage struct {
	emoji stream.Emoji
}

func (i *emojiImage) ID() string { return i.emoji.ID }

// Draw paints the glyph into a w×h box at the origin of s.
func (i *emojiImage) Draw(s *stream.Stream, w, h float64, rendering string) {
	if i.emoji.Width <= 0 || i.emoji.Height <= 0 {
		return
	}
	name := s.AddImage(i, rendering == "auto", 1)
	s.Transform(w, 0, 0, -h, 0, h)
	s.DrawXObject(name)
}

// Embed writes the image XObject, with its soft mask. Color glyphs are
// stored as the font has them. A glyph whose PNG cannot be decoded is
// reported and written as a transparent pixel: the font is input like any
// other, and the rest of the document is still written.
func (i *emojiImage) Embed(logger *slog.Logger, pdf *writer.PDF, interpolate bool, dpiRatio float64) (writer.Ref, error) {
	raster, err := NewRaster(i.emoji.ID, i.emoji.PNG, Orientation{}, Options{})
	if err != nil {
		logging.Errorf(logger, "Failed to load the color glyph %s: %s", i.emoji.ID, err)
		raster = &Raster{id: i.emoji.ID, pixmap: pixmap{width: 1, height: 1, components: 1, samples: []byte{0}, alpha: []byte{0}}}
	}
	return raster.Embed(logger, pdf, interpolate, dpiRatio)
}
