package fonts

import (
	"math"

	gtfont "github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/harfbuzz"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// vmetric holds the metrics of a code in vertical writing, in thousandths of
// an em (ISO 32000-1 section 9.7.4.3): the vertical displacement w1, negative
// as it moves down, and the position vector v from the origin of the glyph
// in horizontal writing to its origin in vertical writing.
type vmetric struct {
	w1, vx, vy float64
}

// VerticalName returns the name of the font resource that shows the font in
// vertical writing: a Type0 font with the Identity-V encoding that shares
// the descendant CIDFont, and so the codes, of the horizontal one.
func (f *Font) VerticalName() string { return f.Hash + "V" }

// UsesVertical reports whether glyphs of the font are shown in vertical
// writing.
func (f *Font) UsesVertical() bool { return len(f.vertical) > 0 }

// glyph returns the glyph index that cid shows.
func (f *Font) glyph(cid uint16) uint16 {
	if !f.identity {
		if int(cid) < len(f.order) {
			return f.order[cid]
		}
		return cid
	}
	if g, ok := f.fullGlyphs[cid]; ok {
		return g
	}
	return cid
}

// VerticalAdvance returns the advance of cid in vertical writing, downwards
// and in thousandths of an em. The first time, it is measured on the face at
// size px and rounded like the shaper rounds, and the metrics of the code are
// recorded for the W2 array: the advance, and the vertical origin of the
// glyph that [textfonts.Face.VerticalOrigin] gives.
func (f *Font) VerticalAdvance(cid uint16, size float64) float64 {
	if m, ok := f.vertical[cid]; ok {
		return -m.w1
	}
	gid := gtfont.GID(f.glyph(cid))
	_, y := f.Face.HB(textfonts.ToUnits(size)).GlyphAdvanceForDirection(gid, harfbuzz.TopToBottom)
	advance := math.RoundToEven(float64(-y) * 1000 / textfonts.UnitsPerPx / size)
	upem := float64(f.Face.GoText.Upem())
	x, oy := f.Face.VerticalOrigin(uint16(gid))
	if f.vertical == nil {
		f.vertical = map[uint16]vmetric{}
	}
	f.vertical[cid] = vmetric{
		w1: -advance,
		vx: float64(x) * 1000 / upem,
		vy: float64(oy) * 1000 / upem,
	}
	return advance
}

// VerticalOrigin returns the position vector of cid recorded by
// [Font.VerticalAdvance], in thousandths of an em.
func (f *Font) VerticalOrigin(cid uint16) (vx, vy float64) {
	m := f.vertical[cid]
	return m.vx, m.vy
}

// verticalArray builds the W2 array of a CIDFont (ISO 32000-1 section
// 9.7.4.3): a first code followed by the list of the w1, vx and vy of the
// consecutive codes that have them.
func verticalArray(metrics map[uint16]vmetric) writer.Array {
	var out writer.Array
	var run writer.Array
	prev := -2
	for _, cid := range sortedKeys(metrics) {
		if int(cid) != prev+1 {
			if run != nil {
				out = append(out, run)
			}
			out = append(out, writer.Int(cid))
			run = writer.Array{}
		}
		m := metrics[cid]
		run = append(run, writer.Real(m.w1), writer.Real(m.vx), writer.Real(m.vy))
		prev = int(cid)
	}
	if run != nil {
		out = append(out, run)
	}
	return out
}
