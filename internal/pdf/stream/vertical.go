package stream

import (
	"math"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// ShowVerticalLine shows the glyphs of a laid out vertical line, inside a
// text object. text is the text of the layout the clusters of the line point
// into. The line runs down from (x, y), in a user space that grows down like
// the one of the page: x is its central baseline.
//
// Upright runs are shown in vertical writing, with the vertical origin of
// each glyph on the central baseline (ISO 32000-1 section 9.7.4.3). Sideways
// runs are shown as horizontal text turned 90° clockwise, with the middle of
// the ascent and descent of their face on the central baseline. The text
// matrix is set for each run. Color glyphs are not drawn.
func (s *Stream) ShowVerticalLine(line *linebreak.Line, text string, x, y float64) {
	pen := y
	for _, run := range line.Runs {
		if run.Orientation == shape.Upright {
			s.showUpright(run, text, x, pen)
		} else {
			s.showSideways(run, text, x, pen)
		}
		for _, g := range run.Glyphs {
			pen += g.XAdvancePx()
		}
	}
}

// showSideways shows a run turned 90° clockwise, from (x, y).
func (s *Stream) showSideways(run *linebreak.Run, text string, x, y float64) {
	if len(run.Glyphs) == 0 || run.Size < MinFontSize || run.Face == nil {
		return
	}
	m := run.Face.Metrics(run.Size)
	central := textfonts.FromUnits(m.Ascent-m.Descent) / 2
	s.SetTextMatrix(0, 1, 1, 0, x-central, y)
	emojis := len(s.emojis)
	s.lineAdvance = 0
	shift := 0.0
	s.ShowRun(run, text, &shift)
	s.emojis = s.emojis[:emojis]
}

// showUpright shows a run upright from (x, y), in the vertical font of its
// face.
func (s *Stream) showUpright(run *linebreak.Run, text string, x, y float64) {
	if len(run.Glyphs) == 0 || run.Size < MinFontSize || run.Face == nil {
		return
	}
	font := s.AddFont(run.Face)
	size := run.Size
	if font.Bitmap() {
		s.showUprightPlaced(run, text, font, x, y)
		return
	}
	s.SetTextMatrix(1, 0, 0, -1, x, y)
	s.SetFontSize(font.VerticalName(), size)
	s.byteCodes = false

	// toTJ converts px to thousandths of the font size. In vertical
	// writing, positive adjustments move down, the way the line goes.
	toTJ := func(px float64) float64 { return px * 1000 / size }
	var elements []fonts.TJElement
	flush := func() {
		s.ShowGlyphs(elements)
		elements = elements[:0]
	}
	pen := y     // where the pen of the next glyph is
	shift := 0.0 // the advance of empty glyphs not moved by yet
	for i, g := range run.Glyphs {
		advance := g.XAdvancePx()
		if g.Empty {
			shift += advance
			pen += advance
			continue
		}
		cid := s.cid(font, run, i, text, advance)
		logical := font.VerticalAdvance(cid, size)
		offset := toTJ(g.XOffsetPx())
		el := fonts.TJElement{
			CID:    cid,
			Before: toTJ(shift) + offset,
			Adjust: toTJ(advance) - offset - logical,
		}
		shift = 0
		if across := g.YOffsetPx(); across != 0 {
			// The text matrix is the only way to move across a vertical
			// line: the glyph gets its own, and the next ones the line's.
			flush()
			s.SetTextMatrix(1, 0, 0, -1, x+across, pen)
			el.Before, el.Adjust = offset, 0
			s.ShowGlyphs([]fonts.TJElement{el})
			s.SetTextMatrix(1, 0, 0, -1, x, pen+advance)
		} else {
			elements = append(elements, el)
		}
		pen += advance
	}
	flush()
}

// showUprightPlaced shows an upright run of a font that has no vertical
// writing, such as a bitmap font, glyph by glyph: each one is shown as
// horizontal text from the point its vertical origin puts it at.
func (s *Stream) showUprightPlaced(run *linebreak.Run, text string, font *fonts.Font, x, y float64) {
	upem := float64(run.Face.GoText.Upem())
	pen := y
	for i, g := range run.Glyphs {
		advance := g.XAdvancePx()
		if !g.Empty {
			ox, oy := run.Face.VerticalOrigin(uint16(g.ID))
			scale := run.Size / upem
			s.SetTextMatrix(1, 0, 0, -1,
				x+g.YOffsetPx()-float64(ox)*scale,
				pen+g.XOffsetPx()+float64(oy)*scale)
			if !g.Missing() {
				// The text of the glyph is the one of its cluster in the
				// whole run.
				s.cid(font, run, i, text, advance)
			}
			one := *run
			glyph := g
			glyph.XAdvance, glyph.XOffset, glyph.YOffset = 0, 0, 0
			one.Glyphs = []linebreak.Glyph{glyph}
			emojis := len(s.emojis)
			s.lineAdvance = 0
			shift := 0.0
			s.ShowRun(&one, text, &shift)
			s.emojis = s.emojis[:emojis]
		}
		pen += advance
	}
}

// cid returns the code that shows glyph i of run, and records its text.
func (s *Stream) cid(font *fonts.Font, run *linebreak.Run, i int, text string, advance float64) uint16 {
	g := run.Glyphs[i]
	if g.Missing() && run.Ellipsis == "" {
		r, _ := utf8.DecodeRuneInString(text[min(run.Start+int(g.Cluster), len(text)):])
		logging.Warnf(s.opts.Logger, ".notdef glyph rendered for Unicode string unsupported by fonts: \"%s\" (U+%04X)", string(r), r)
		return font.MissingCID(r, math.RoundToEven(advance*1000/run.Size))
	}
	cid := font.CID(uint16(g.ID))
	if !font.HasText(cid) {
		font.SetText(cid, clusterText(run, i, text))
	}
	return cid
}
