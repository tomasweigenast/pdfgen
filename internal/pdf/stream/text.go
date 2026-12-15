package stream

import (
	"math"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// MinFontSize is the smallest font size worth drawing: the PDF writer keeps
// six decimals.
const MinFontSize = 1e-6

// ShowLine shows the glyphs of a laid out line at the current text matrix.
// text is the text of the layout the clusters of the line point into.
func (s *Stream) ShowLine(line *linebreak.Line, text string) {
	s.lineAdvance = 0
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
	if run.Face == nil {
		// No font has the characters of the run, so all it holds is the
		// movement of a tab: there is nothing to show.
		for _, g := range run.Glyphs {
			if g.Empty {
				*shift += g.XAdvancePx()
			}
		}
		return
	}
	font := s.AddFont(run.Face)
	size := run.Size
	s.SetFont(font, size)

	// toTJ converts px to thousandths of the font size.
	toTJ := func(px float64) float64 { return px * 1000 / size }

	// The elements are kept between runs. A run drawn while this one is
	// (an emoji drawn from its SVG document) gets its own.
	elements := s.tjElements[:0]
	s.tjElements = nil
	defer func() { s.tjElements = elements[:0] }()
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
		case g.Failed() && run.Ellipsis == "":
			// The shaper failed on the run, and said so once: the
			// glyph is drawn as .notdef without a warning for each
			// character. An ellipsis takes the default branch, which
			// keeps its ToUnicode mapping.
			r, _ := utf8.DecodeRuneInString(text[min(run.Start+int(g.Cluster), len(text)):])
			cid = font.MissingCID(r, math.RoundToEven(toTJ(advance)))
		case g.Missing() && run.Ellipsis == "":
			r, _ := utf8.DecodeRuneInString(text[min(run.Start+int(g.Cluster), len(text)):])
			logging.Warnf(s.opts.Logger, ".notdef glyph rendered for Unicode string unsupported by fonts: \"%s\" (U+%04X)", string(r), r)
			cid = font.MissingCID(r, math.RoundToEven(toTJ(advance)))
		default:
			cid = font.CID(uint16(g.ID))
			if !font.HasText(cid) {
				font.SetText(cid, clusterText(run, i, text))
			}
		}

		offset := toTJ(g.XOffsetPx())
		logical := font.LogicalWidth(cid, size)
		if color := run.Face.Color(); color.Any() && !g.Missing() {
			// A face with an SVG table is drawn from it alone, even for
			// the glyphs it has no document for.
			var e Emoji
			var ok bool
			switch {
			case color.SVG:
				e, ok = s.svgEmoji(run.Face, font, g, s.lineAdvance)
			case color.PNG:
				e, ok = s.pngEmoji(run.Face, font, g, size, logical, s.lineAdvance)
			default:
				// The glyph is placed by its advance less its adjustment,
				// which is in thousandths of an em but taken as ems. The
				// adjustment counts the offset of the glyph in 1024ths of
				// a px per px of font size.
				kerning := logical + g.XOffsetPx()*1024/size - toTJ(advance)
				e, ok = s.colrEmoji(run.Face, font, g, s.lineAdvance-kerning*size)
			}
			if ok {
				s.emojis = append(s.emojis, e)
			}
		}
		s.lineAdvance += advance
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
	cluster := int(glyphs[i].Cluster)
	rtl := run.RTL()
	// The glyph that comes before in reading order.
	if prev := i - 1; !rtl && prev >= 0 && int(glyphs[prev].Cluster) == cluster {
		return ""
	}
	if next := i + 1; rtl && next < len(glyphs) && int(glyphs[next].Cluster) == cluster {
		return ""
	}
	// The end of the cluster is the nearest other cluster after it in
	// reading order.
	end := run.End - run.Start
	for j := range glyphs {
		c := int(glyphs[j].Cluster)
		if c > cluster && c < end {
			end = c
		}
	}
	lo := min(run.Start+cluster, len(text))
	hi := min(run.Start+end, len(text))
	if !rtl {
		return text[lo:hi]
	}
	// Text extraction reverses the text of right-to-left runs, so the
	// characters of a ligature are mapped in visual order to come back in
	// logical order.
	r := []rune(text[lo:hi])
	slices.Reverse(r)
	return string(r)
}

// Emoji is a glyph drawn from an image of its font instead of its outline.
// Showing a line records its color glyphs, and the caller draws them with the
// text matrix gone, as images placed from the baseline origin of the line.
type Emoji struct {
	// ID identifies the image across the document.
	ID string
	// PNG is the image, Width by Height pixels. For a glyph drawn from an
	// SVG document, SVG is the document and PNG is empty.
	PNG           []byte
	Width, Height int
	SVG           []byte
	// A and D scale the box of one font size by one font size that the image
	// fills: A horizontally and D vertically.
	A, D float64
	// E is the distance in px from the origin of the line to the glyph, and
	// F the distance from the baseline to its top, both to the right and
	// down.
	E, F float64
	// LineTop is set for glyphs that hang from the top of their line box:
	// their F is then the opposite of the baseline of the line, which only
	// the caller knows.
	LineTop bool
}

// TakeEmojis returns the color glyphs shown since the last call and forgets
// them.
func (s *Stream) TakeEmojis() []Emoji {
	e := s.emojis
	s.emojis = nil
	return e
}

// pngEmoji returns the image of glyph g of a face with PNG bitmaps, shown at
// size px. logical is the advance of the glyph in thousandths of an em, and
// advance the width in px of the glyphs before it in the line.
//
// The image is as wide as the glyph advances, keeps its proportions, and
// hangs from the top of the em box, which the ascent of the face sets from
// the baseline.
func (s *Stream) pngEmoji(face *textfonts.Face, font *fonts.Font, g linebreak.Glyph, size, logical, advance float64) (Emoji, bool) {
	id := font.Hash + strconv.Itoa(int(g.ID))
	data, w, h, ok := s.glyphPNG(id, func() ([]byte, int, int, bool) { return face.GlyphPNG(uint16(g.ID)) })
	if !ok || h == 0 {
		return Emoji{}, false
	}
	d := logical / 1000
	ascent := textfonts.FromUnits(face.Metrics(size).Ascent)
	return Emoji{
		ID:  id,
		PNG: data, Width: w, Height: h,
		A: float64(w) / float64(h) * d,
		D: d,
		E: advance,
		F: ascent/size - size,
	}, true
}

// svgEmoji returns the image of glyph g of a face with an SVG table. The
// document fills a box of one font size by one font size placed at the
// baseline origin of the glyph, which is what the em square of a document
// without a viewBox starts at.
func (s *Stream) svgEmoji(face *textfonts.Face, font *fonts.Font, g linebreak.Glyph, advance float64) (Emoji, bool) {
	id := font.Hash + strconv.Itoa(int(g.ID))
	doc, ok := s.glyphDocument(id, func() ([]byte, bool) { return face.GlyphSVG(uint16(g.ID)) })
	if !ok {
		return Emoji{}, false
	}
	return Emoji{ID: id, SVG: doc, A: 1, D: 1, E: advance}, true
}

// colrEmoji returns the image of glyph g of a face with a COLR table, e px
// from the origin of the line. The document fills a box of one font size by
// one font size that hangs from the top of the line box.
func (s *Stream) colrEmoji(face *textfonts.Face, font *fonts.Font, g linebreak.Glyph, e float64) (Emoji, bool) {
	id := font.Hash + strconv.Itoa(int(g.ID))
	doc, ok := s.glyphDocument(id, func() ([]byte, bool) { return face.GlyphCOLR(uint16(g.ID)) })
	if !ok {
		return Emoji{}, false
	}
	return Emoji{ID: id, SVG: doc, A: 1, D: 1, E: e, LineTop: true}, true
}
