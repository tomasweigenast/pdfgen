package linebreak

import (
	"math"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/gotext/bidi"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// keptLine is the line a layout was split with, in the compact form a text
// box keeps until it is drawn: a glyph takes 8 bytes, and the values of the
// few glyphs that have more are kept apart. It is what Reactivate would lay
// out again, without width, so drawing takes it instead of shaping the text
// once more. The justification of the line is applied to it without
// shaping, see justified.
//
// It holds nothing the layout has: the text, the style and the size of the
// font are those of the layout it belongs to, whose text and style are never
// changed without dropping it.
type keptLine struct {
	nextLine int32 // see Layout.nextLine

	runs    []keptRun
	glyphs  []keptGlyph
	offsets []keptOffsets
}

type keptRun struct {
	face       *fonts.Face
	first      int32 // cluster of the first glyph
	start, end int32
	spacing    int32
	n          int32 // glyphs
	script     language.Script
	level      bidi.Level
	tab        bool
	orient     shape.Orientation
}

type keptGlyph struct {
	id uint16
	// state is the state of the shaped glyph (shape.Glyph.State), which
	// takes the 3 low bits, and the two marks below.
	state uint8
	// cluster is the cluster of the glyph less that of the glyph before it.
	cluster  int8
	xAdvance int32
}

const (
	keptEmpty      = 1 << 6 // the glyph is Empty
	keptHasOffsets = 1 << 7 // the glyph has an entry in keptLine.offsets
	keptShape      = keptEmpty - 1
)

// keptOffsets are the values of a glyph that are zero for most of them.
type keptOffsets struct {
	yAdvance, xOffset, yOffset int32
}

// newKeptLine returns the line in compact form, or nil when it holds
// something that form cannot: it is meant for the lines of text.
func newKeptLine(l *Layout, line *Line, next int) *keptLine {
	size := fonts.FromUnits(fonts.ToUnits(l.Style.Font.Size))
	length, n := 0, 0
	for _, r := range line.Runs {
		length += r.End - r.Start
		n += len(r.Glyphs)
		if r.Size != size || r.Ellipsis != "" || r.End > math.MaxInt32 || r.spacing > math.MaxInt32 || r.spacing < math.MinInt32 {
			return nil
		}
	}
	if line.Start != 0 || line.Length != length || line.RTL != l.Style.rtl() || !line.paragraphStart {
		return nil
	}
	k := &keptLine{nextLine: int32(next), runs: make([]keptRun, len(line.Runs)), glyphs: make([]keptGlyph, 0, n)}
	for i, r := range line.Runs {
		kr := keptRun{
			face: r.Face, start: int32(r.Start), end: int32(r.End), spacing: int32(r.spacing),
			n: int32(len(r.Glyphs)), script: r.Script, level: r.Level, tab: r.tab, orient: r.Orientation,
		}
		if len(r.Glyphs) > 0 {
			kr.first = r.Glyphs[0].Cluster
		}
		k.runs[i] = kr
		cluster := kr.first
		for _, g := range r.Glyphs {
			delta := int64(g.Cluster) - int64(cluster)
			if g.ID > math.MaxUint16 || delta < math.MinInt8 || delta > math.MaxInt8 {
				return nil
			}
			cluster = g.Cluster
			kg := keptGlyph{id: uint16(g.ID), state: g.State(), cluster: int8(delta), xAdvance: g.XAdvance}
			if g.Empty {
				kg.state |= keptEmpty
			}
			if g.YAdvance != 0 || g.XOffset != 0 || g.YOffset != 0 {
				kg.state |= keptHasOffsets
				k.offsets = append(k.offsets, keptOffsets{g.YAdvance, g.XOffset, g.YOffset})
			}
			k.glyphs = append(k.glyphs, kg)
		}
	}
	return k
}

// expand returns the line the glyphs were kept from, as a line of l.
func (k *keptLine) expand(l *Layout) *Line {
	line := &Line{
		Length: 0, RTL: l.Style.rtl(), layout: l, paragraphStart: true,
	}
	size := fonts.FromUnits(fonts.ToUnits(l.Style.Font.Size))
	runs := make([]Run, len(k.runs))
	line.Runs = make([]*Run, len(k.runs))
	glyphs := make([]Glyph, len(k.glyphs))
	gi, oi := 0, 0
	for i, kr := range k.runs {
		n := int(kr.n)
		out := glyphs[gi : gi+n : gi+n]
		cluster := kr.first
		for j := range out {
			kg := k.glyphs[gi+j]
			cluster += int32(kg.cluster)
			g := Glyph{Glyph: shape.Glyph{
				ID: uint32(kg.id), Cluster: cluster, XAdvance: kg.xAdvance,
			}.WithState(kg.state & keptShape), Empty: kg.state&keptEmpty != 0}
			if kg.state&keptHasOffsets != 0 {
				o := k.offsets[oi]
				oi++
				g.YAdvance, g.XOffset, g.YOffset = o.yAdvance, o.xOffset, o.yOffset
			}
			out[j] = g
		}
		gi += n
		runs[i] = Run{
			Face: kr.face, Size: size, Start: int(kr.start), End: int(kr.end),
			Level: kr.level, Script: kr.script, Glyphs: out,
			Orientation: kr.orient, tab: kr.tab, spacing: int(kr.spacing),
		}
		line.Length += int(kr.end - kr.start)
		line.Runs[i] = &runs[i]
	}
	return line
}

// keepLine keeps the first line of the layout, laid out as drawing does it.
// It is called by the splits whose layouts are drawn, just before release.
func (l *Layout) keepLine() {
	l.kept = nil
	if l.Text == "" || l.Text != l.source || l.justify || l.ellipsize || l.Style.vertical() {
		return
	}
	if l.width >= 0 || l.wrap != wrapWord {
		// The line was laid out to fit a width: drawing lays it out
		// without one.
		l.setWidth(-1)
		l.setWrap(wrapWord)
		l.setText(l.Text, false)
	}
	line, next := l.firstLine()
	l.kept = newKeptLine(l, line, next)
}

// KeepLineOf gives l the line that other kept when it was split, so that
// drawing l does not lay its text out again: l is the layout of the same
// text and style, set with another justification spacing. It does nothing
// when other has no line to give or is a layout of another text or style.
// What l computed from its text is dropped, as the line makes it useless.
func (l *Layout) KeepLineOf(other *Layout) {
	if other == nil || other.kept == nil || other.Text != l.Text || other.Style != l.Style {
		return
	}
	l.kept = other.kept
	l.releasedRTL = l.Style.rtl()
	l.textBuffers = nil
	l.line, l.built = nil, false
	l.glyphScratch, l.reuse = nil, false
	l.view, l.para = view{}, nil
	l.released = true
}

// reactivateKept makes l the layout Reactivate lays out for style, from the
// line kept when it was split. It reports false, leaving l as it was, when
// the kept line is not that layout: another style, or a justification that
// cannot be applied without shaping.
func (l *Layout) reactivateKept(style *Style) bool {
	k := l.kept
	if k == nil || l.Style != style {
		return false
	}
	line := l.justified(k)
	if line == nil {
		return false
	}
	l.features = nil
	l.width = -1
	l.wrap = wrapWord
	l.reactivated = true
	l.source, l.justify, l.released = l.Text, true, false
	l.textBuffers = nil
	l.line, l.nextLine, l.built = line, int(k.nextLine), true
	return true
}

// justified returns the kept line with the justification spacing of l
// added to the spaces, as laying the text out again with it as word-spacing
// does, or nil when that cannot be told from the kept glyphs.
//
// With word-spacing every space is an item of its own, shaped apart from
// the words around it. A line shaped as one item gives the same glyphs
// where the shaper says it is safe to break the text, so the line is cut
// there, and the spaces are widened as positionItemGlyphs and letterSpace
// do. It is done for a line of one run of left-to-right text of Latin
// characters in the face of the space, which is almost every line of a
// text; anything else is laid out again.
func (l *Layout) justified(k *keptLine) *Line {
	spacing := clampSpacing(l.JustificationSpacing)
	if spacing == 0 {
		return k.expand(l)
	}
	s := l.Style
	text := l.Text
	if s.WordSpacing != 0 || s.LetterSpacing != 0 || len(k.runs) != 1 || s.rtl() {
		return nil
	}
	run := k.runs[0]
	if run.level != 0 || run.tab || run.face == nil || run.orient != shape.Horizontal ||
		run.start != 0 || int(run.end) != len(text) || text == " " || !plainLatin(text) {
		return nil
	}
	if l.ctx.Fonts.Resolver(l.description(), s.shapingLanguage()).Face(' ') != run.face {
		return nil
	}

	// The items are the runs of characters of the same spacing.
	spaceSpacing := int(spacing * fonts.UnitsPerPx)
	last := len(text) - 1
	type item struct {
		start, end  int // bytes
		first, end2 int // glyphs
		spacing     int
		spaced      bool
	}
	var items []item
	for i, r := range text {
		sp, spaced := 0, false
		if r == ' ' || r == '\u00a0' {
			spaced = true
			sp = spaceSpacing
			if i == 0 || i == last {
				sp *= 2
			}
		}
		if n := len(items); n == 0 || items[n-1].spacing != sp || items[n-1].spaced != spaced {
			items = append(items, item{start: i, spacing: sp, spaced: spaced})
		}
	}
	whole := k.expand(l).Runs[0]
	glyphs := whole.Glyphs
	// Cut the glyphs where the items are. A cut is safe when a glyph
	// starts a cluster there and none of those glyphs is unsafe to break.
	j := 0
	for i := range items {
		it := &items[i]
		it.end = len(text)
		if i+1 < len(items) {
			it.end = items[i+1].start
		}
		it.first = j
		if i > 0 {
			for j < len(glyphs) && int(glyphs[j].Cluster) < it.start {
				j++
			}
			it.first = j
			if j == len(glyphs) || int(glyphs[j].Cluster) != it.start {
				return nil
			}
			for m := j; m < len(glyphs) && int(glyphs[m].Cluster) == it.start; m++ {
				if glyphs[m].UnsafeToBreak() {
					return nil
				}
			}
		}
		it.end2 = len(glyphs)
		if i > 0 {
			items[i-1].end2 = j
		}
	}

	line := &Line{Length: len(text), layout: l, paragraphStart: true}
	runs := make([]Run, len(items))
	line.Runs = make([]*Run, len(items))
	for i, it := range items {
		gs := glyphs[it.first:it.end2:it.end2]
		for g := range gs {
			gs[g].Cluster -= int32(it.start)
		}
		if it.spaced {
			// A space is a character and a cluster of its own.
			off, n := 0, 0
			for _, r := range text[it.start:it.end] {
				if n >= len(gs) || int(gs[n].Cluster) != off {
					return nil
				}
				off += utf8.RuneLen(r)
				n++
			}
			if n != len(gs) {
				return nil
			}
			if it.spacing != 0 {
				left, _ := distributeSpacing(it.spacing)
				for g := range gs {
					gs[g].XAdvance += int32(it.spacing)
					gs[g].XOffset += int32(left)
				}
			}
		}
		runs[i] = Run{
			Face: whole.Face, Size: whole.Size, Start: it.start, End: it.end,
			Script: whole.Script, Glyphs: gs, Orientation: whole.Orientation,
			spacing: it.spacing,
		}
		line.Runs[i] = &runs[i]
	}
	adjustLineLetterSpacing(line)
	return line
}

// plainLatin reports whether text is valid and holds only the characters of
// Latin scripts, general punctuation and spaces that neither combine,
// join nor change the direction of the text around them, so that a space
// between two of them is a boundary of both clusters and grapheme clusters.
func plainLatin(text string) bool {
	if !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		switch {
		case r >= 0x20 && r <= 0x7e,
			r >= 0xa0 && r <= 0x2ff && r != 0xad,
			r >= 0x2010 && r <= 0x2027,
			r >= 0x2030 && r <= 0x203e,
			r == 0x20ac:
		default:
			return false
		}
	}
	return true
}
