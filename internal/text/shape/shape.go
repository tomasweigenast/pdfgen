package shape

import (
	"math"
	"sync"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Glyph is a positioned glyph. Advances and offsets are in 1/1024 px, the
// unit of the fonts package, with y growing upwards as in the font.
//
// The glyphs of a vertical line are given in the frame of the line: the line
// turned 90° counterclockwise, so that it runs to the right like horizontal
// text. X is then along the line, downwards on the page, and Y across it,
// to the right on the page. Sideways glyphs are shaped as horizontal text and
// need nothing more. For upright glyphs, XAdvance is the vertical advance,
// and the offsets are those the shaper adds to the vertical origin of the
// glyph (see [fonts.Face.VerticalOrigin]): XOffset moves it down and YOffset
// to the right.
type Glyph struct {
	// ID is the glyph index in the face. Zero is .notdef.
	ID uint32
	// failed marks a .notdef that stands for a character the shaper failed
	// on, as opposed to one the face has no glyph for. It sits after ID and
	// takes 4 bytes of the glyph with its padding.
	failed bool
	// flags are the shaper's glyph flags, see [Glyph.UnsafeToBreak]. They
	// fill the padding after failed.
	flags glyphFlags
	// Cluster is the byte offset, in the UTF-8 encoding of the shaped text,
	// of the first character of the cluster the glyph belongs to. It is 32
	// bits wide, as HarfBuzz clusters are.
	Cluster int32

	XAdvance, YAdvance int32
	XOffset, YOffset   int32
}

// glyphFlags holds the unsafe-to-break and unsafe-to-concat bits of a glyph.
type glyphFlags uint8

const (
	flagUnsafeToBreak glyphFlags = 1 << iota
	flagUnsafeToConcat
)

// UnsafeToBreak reports whether the shaping of the run cannot be split at
// the start of the cluster of the glyph. Where it is false, shaping the text
// before and after the start of the cluster separately gives the glyphs the
// whole text gives, with the clusters of the second part offset by the
// length of the first. A glyph that is not the first of its cluster carries
// the flag of the cluster, so check the glyph at which a cluster begins.
// It is always set where the text is not shaped by a font: a glyph that
// stands for a failure, which no split can be trusted on.
func (g Glyph) UnsafeToBreak() bool { return g.flags&flagUnsafeToBreak != 0 }

// UnsafeToConcat reports whether changing the text on one side of the start
// of the cluster of the glyph might change the shaping of the other side.
// Pieces of text that are both clear of it at the joint can be shaped apart
// and concatenated, which also holds across a split that is UnsafeToBreak
// where the text next to it changes, as with a hyphen at a line end.
// UnsafeToBreak implies it. Only the HarfBuzz shaper (cgo) looks for the
// cases beyond UnsafeToBreak, as it costs time the pure Go shaper does not
// spend: there, this flag is the same as UnsafeToBreak. Use it only as a hint
// to make the reshaping cheaper, and rely on UnsafeToBreak for correctness.
func (g Glyph) UnsafeToConcat() bool { return g.flags&flagUnsafeToConcat != 0 }

// State packs the failure mark and the flags of the glyph in one byte, for
// keeping glyphs in a compact form. WithState puts them back.
func (g Glyph) State() uint8 {
	s := uint8(g.flags) << 1
	if g.failed {
		s |= 1
	}
	return s
}

// WithState returns g with the failure mark and the flags that State
// packed.
func (g Glyph) WithState(s uint8) Glyph {
	g.failed = s&1 != 0
	g.flags = glyphFlags(s >> 1)
	return g
}

// Failed reports whether the glyph is a .notdef that replaces a run the
// shaper failed on. The failure was already warned of, once for the run.
func (g Glyph) Failed() bool { return g.failed }

// Missing reports whether the glyph is .notdef, which means the face has
// no glyph for the character.
func (g Glyph) Missing() bool { return g.ID == 0 }

// XAdvancePx returns the horizontal advance in px.
func (g Glyph) XAdvancePx() float64 { return fonts.FromUnits(g.XAdvance) }

// YAdvancePx returns the vertical advance in px.
func (g Glyph) YAdvancePx() float64 { return fonts.FromUnits(g.YAdvance) }

// XOffsetPx returns the horizontal offset in px.
func (g Glyph) XOffsetPx() float64 { return fonts.FromUnits(g.XOffset) }

// YOffsetPx returns the vertical offset in px.
func (g Glyph) YOffsetPx() float64 { return fonts.FromUnits(g.YOffset) }

// Run is a piece of text shaped with a single face, size, script and
// direction.
type Run struct {
	// Text holds the characters of the paragraph and Start:End the part to
	// shape. The rest is context for contextual shaping and joining.
	Text       []rune
	Start, End int

	Face *fonts.Face
	// Size is the font size in px, truncated to the 1/1024 px grid.
	Size float64
	// Variations, when set, are applied to Face before shaping. Leave it
	// empty when Face already is the right instance.
	Variations []font.Variation
	// Features are applied after the features of the @font-face rule of the
	// face, so they win on conflicts.
	Features []fonts.Feature

	// Lang and Script are detected from the text when empty.
	Lang   language.Language
	Script language.Script
	RTL    bool
	// Orientation tells how the run sits in its line. Upright runs are
	// shaped top to bottom, with the vertical features of the font, and
	// RTL is ignored; the others are shaped as horizontal text.
	Orientation Orientation

	// Hyphen appends a hyphen to the run, in the cluster of its last
	// character, as when a line is broken inside a word: U+2010, or
	// U+002D when the face has no glyph for U+2010.
	Hyphen bool
}

// Shaper converts a run into glyphs in visual order.
type Shaper interface {
	Shape(r Run) []Glyph
}

// GoText shapes with the go-text HarfBuzz implementation.
//
// The font is scaled to int(size*1024), so advances come out as integers in
// 1/1024 px with the rounding of the shaping engine, and clusters are
// computed per character (HB_BUFFER_CLUSTER_LEVEL_MONOTONE_CHARACTERS).
type GoText struct{}

// Shape implements Shaper.
func (GoText) Shape(r Run) []Glyph {
	if r.Face == nil || r.Start >= r.End || r.End > len(r.Text) {
		return nil
	}
	face := r.Face
	if len(r.Variations) > 0 {
		face = face.Instance(r.Variations)
	}
	runes := r.Text[r.Start:r.End]

	buf := face.Buffer()
	defer face.ReleaseBuffer(buf)
	buf.AddRunes(r.Text, r.Start, r.End-r.Start)
	if r.Hyphen {
		// AddRune drops the text after the run from the shaping context,
		// so the hyphen is shaped as the last character of the text.
		if face.HasGlyph('\u2010') {
			buf.AddRune('\u2010', r.End-1)
		} else if face.HasGlyph('-') {
			buf.AddRune('-', r.End-1)
		}
	}
	// Runs are flagged as the beginning and end of a text, which only
	// changes how broken clusters are shown; the surrounding characters
	// are still used as context.
	buf.Flags = harfbuzz.Bot | harfbuzz.Eot
	buf.ClusterLevel = harfbuzz.MonotoneCharacters
	buf.Props.Direction = harfbuzz.LeftToRight
	switch {
	case r.Orientation == Upright:
		buf.Props.Direction = harfbuzz.TopToBottom
	case r.RTL:
		buf.Props.Direction = harfbuzz.RightToLeft
	}
	buf.Props.Script = r.Script
	if buf.Props.Script == 0 {
		buf.Props.Script = detectScript(runes)
	}
	buf.Props.Language = r.Lang

	features := make([]fonts.Feature, 0, len(face.Features)+len(r.Features))
	features = append(append(features, face.Features...), r.Features...)
	units := fonts.ToUnits(r.Size)
	buf.Shape(face.HB(units), fonts.HBFeatures(features))

	// Clusters index the paragraph in characters; callers work in bytes of
	// the shaped text.
	scratch := offsetPool.Get().(*[]int)
	defer offsetPool.Put(scratch)
	if cap(*scratch) < len(runes)+1 {
		*scratch = make([]int, len(runes)+1)
	}
	offsets := (*scratch)[:len(runes)+1]
	offsets[0] = 0
	for i, c := range runes {
		offsets[i+1] = offsets[i] + utf8.RuneLen(c)
	}

	glyphs := make([]Glyph, len(buf.Info))
	for i, info := range buf.Info {
		pos := buf.Pos[i]
		glyphs[i] = Glyph{
			ID:       uint32(info.Glyph),
			Cluster:  clusterOffset(offsets[info.Cluster-r.Start]),
			XAdvance: pos.XAdvance,
			YAdvance: pos.YAdvance,
			XOffset:  pos.XOffset,
			YOffset:  pos.YOffset,
			flags:    gotextFlags(info.Mask),
		}
	}
	if r.Orientation == Upright {
		toLineFrame(glyphs, face, units)
	}
	return glyphs
}

func gotextFlags(m harfbuzz.GlyphMask) glyphFlags {
	var f glyphFlags
	if m&harfbuzz.GlyphUnsafeToBreak != 0 {
		f |= flagUnsafeToBreak | flagUnsafeToConcat
	}
	if m&harfbuzz.GlyphUnsafeToConcat != 0 {
		f |= flagUnsafeToConcat
	}
	return f
}

// clusterOffset returns a byte offset as a Glyph.Cluster. Runs are kept
// shorter than 2 GiB of UTF-8 by the callers; a longer one gets the last
// offset that fits rather than a negative one.
func clusterOffset(offset int) int32 {
	return int32(min(offset, math.MaxInt32))
}

// offsetPool keeps the cluster offset tables of GoText.Shape, which are
// only needed while a run is converted.
var offsetPool = sync.Pool{New: func() any { return new([]int) }}

func detectScript(text []rune) language.Script {
	for _, c := range text {
		if s := language.LookupScript(c); s != language.Common && s != language.Inherited {
			return s
		}
	}
	return language.Common
}
