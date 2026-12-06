package stream

import (
	"math"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// MinFontSize is the smallest font size worth drawing: the PDF writer keeps
// six decimals.
const MinFontSize = 1e-6

// ShowLine shows the glyphs of a laid out line at the current text matrix.
// text is the text of the layout the clusters of the line point into.
func (s *Stream) ShowLine(line *linebreak.Line, text string) {
	shift := 0.0
	for _, run := range line.Runs {
		s.ShowRun(run, text, &shift)
	}
}

// ShowRun shows the glyphs of one run, in the PDF font of its face. text is
// the text of the layout the clusters of the run point into. shift is the
// movement in px, to the right, that empty glyphs owe to the next glyph shown,
// which may be in another run.
func (s *Stream) ShowRun(run *linebreak.Run, text string, shift *float64) {
	if len(run.Glyphs) == 0 || run.Size < MinFontSize {
		return
	}
	font := s.AddFont(run.Face)
	size := run.Size
	s.SetFont(font, size)

	// toTJ converts px to thousandths of the font size.
	toTJ := func(px float64) float64 { return px * 1000 / size }

	var elements []fonts.TJElement
	flush := func() {
		s.ShowGlyphs(elements)
		elements = elements[:0]
	}
	for i, g := range run.Glyphs {
		advance := g.XAdvancePx()
		if g.Empty {
			*shift += advance
			continue
		}

		var cid uint16
		switch {
		case g.Missing() && run.Ellipsis == "":
			r, _ := utf8.DecodeRuneInString(text[min(run.Start+g.Cluster, len(text)):])
			logging.Warnf(".notdef glyph rendered for Unicode string unsupported by fonts: \"%s\" (U+%04X)", string(r), r)
			cid = font.MissingCID(r, math.RoundToEven(toTJ(advance)))
		default:
			cid = font.CID(uint16(g.ID))
			if !font.HasText(cid) {
				font.SetText(cid, clusterText(run, i, text))
			}
		}

		offset := toTJ(g.XOffsetPx())
		logical := font.LogicalWidth(cid, size)
		el := fonts.TJElement{
			CID:    cid,
			Before: -(toTJ(*shift) + offset),
			Adjust: logical + offset - toTJ(advance),
		}
		*shift = 0
		if rise := g.YOffsetPx(); rise != 0 {
			flush()
			s.SetTextRise(rise)
			s.ShowGlyphs([]fonts.TJElement{el})
			s.SetTextRise(0)
			continue
		}
		elements = append(elements, el)
	}
	flush()
}

// clusterText returns the characters glyph i of run stands for, which are
// shown when text is copied from the PDF. A glyph that shares its cluster
// with others, as ligature parts do, gets the text only when it is the
// first of the cluster in reading order.
func clusterText(run *linebreak.Run, i int, text string) string {
	if run.Ellipsis != "" {
		return run.Ellipsis
	}
	glyphs := run.Glyphs
	cluster := glyphs[i].Cluster
	rtl := run.RTL()
	// The glyph that comes before in reading order.
	if prev := i - 1; !rtl && prev >= 0 && glyphs[prev].Cluster == cluster {
		return ""
	}
	if next := i + 1; rtl && next < len(glyphs) && glyphs[next].Cluster == cluster {
		return ""
	}
	// The end of the cluster is the nearest other cluster after it in
	// reading order.
	end := run.End - run.Start
	for j := range glyphs {
		c := glyphs[j].Cluster
		if c > cluster && c < end {
			end = c
		}
	}
	lo := min(run.Start+cluster, len(text))
	hi := min(run.Start+end, len(text))
	return text[lo:hi]
}
