package shape

import (
	"math"
	"slices"
	"unicode"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Orientation tells how the glyphs of a run sit in their line.
type Orientation uint8

const (
	// Horizontal glyphs are set in a horizontal line.
	Horizontal Orientation = iota
	// Upright glyphs are set upright in a vertical line. They are shaped
	// from top to bottom, with the vertical forms of the font.
	Upright
	// Sideways glyphs are set in a vertical line turned 90° clockwise. They
	// are shaped as horizontal text, and turned when drawn.
	Sideways
)

// Vertical_Orientation values of Unicode (UAX #50).
type verticalOrientation uint8

const (
	voR  verticalOrientation = iota // rotated
	voU                             // upright
	voTu                            // vertical form, or else upright
	voTr                            // vertical form, or else rotated
)

// lookupVerticalOrientation returns the Vertical_Orientation of r.
func lookupVerticalOrientation(r rune) verticalOrientation {
	switch {
	case r < 0xa7:
		return voR
	case unicode.Is(voUpright, r):
		return voU
	case unicode.Is(voTransformedUpright, r):
		return voTu
	case unicode.Is(voTransformedRotated, r):
		return voTr
	}
	return voR
}

// Segment is a part of a run of vertical text with one orientation.
type Segment struct {
	// Start and End index the characters of the run, like [Run.Start] and
	// [Run.End].
	Start, End  int
	Orientation Orientation
	// Features are to be added to the features of the run. They select the
	// rotated glyphs of the font (vrt2) for sideways characters it has
	// rotated glyphs for, which are then shaped upright.
	Features []fonts.Feature
}

// rotatedForms are the features that select the glyphs a font has designed
// rotated for vertical text, instead of the vertical forms only: vrt2 holds
// the substitutions of vert, and the two must not be applied together
// (OpenType feature registry).
var rotatedForms = []fonts.Feature{{Tag: "vert", Value: 0}, {Tag: "vrt2", Value: 1}}

var vrt2Tag = ot.MustNewTag("vrt2")

// verticalForms turns off the vertical forms.
var verticalForms = []fonts.Feature{{Tag: "vert", Value: 0}}

// Orient splits the characters r.Start:r.End of r, set in a vertical line,
// into segments of one orientation. The other fields of r tell how the run
// is shaped; Orientation and Hyphen are ignored.
//
// With upright set, for text-orientation: upright, every character is
// upright. Otherwise, for text-orientation: mixed, characters follow their
// Vertical_Orientation (UAX #50): those with U and Tu are upright, those
// with R are sideways, and those with Tr are upright when the face has a
// vertical form for them, which s is used to find out. A combining mark,
// a joiner or a variation selector takes the orientation of the character
// before it, as the clusters of a run must not be split.
//
// Sideways characters are shaped upright with the rotated glyphs of the
// font when it has vertical metrics, a vrt2 feature, and a rotated glyph
// for every character of the segment. Other sideways segments are shaped
// as horizontal text, to be turned when drawn.
func Orient(s Shaper, r Run, upright bool) []Segment {
	if r.Start >= r.End || r.End > len(r.Text) {
		return nil
	}
	if upright {
		return []Segment{{Start: r.Start, End: r.End, Orientation: Upright}}
	}
	var out []Segment
	prev := Upright
	for i := r.Start; i < r.End; i++ {
		c := r.Text[i]
		o := prev
		if i == r.Start || !continuesCluster(c) {
			switch lookupVerticalOrientation(c) {
			case voU, voTu:
				o = Upright
			case voR:
				o = Sideways
			case voTr:
				o = Sideways
				if hasVerticalForm(s, r, c) {
					o = Upright
				}
			}
		}
		if n := len(out); n > 0 && out[n-1].Orientation == o {
			out[n-1].End = i + 1
		} else {
			out = append(out, Segment{Start: i, End: i + 1, Orientation: o})
		}
		prev = o
	}
	if hasRotatedForms(r.Face) {
		for i := range out {
			if out[i].Orientation == Sideways && rotatedGlyphs(s, r, out[i]) {
				out[i].Orientation = Upright
				out[i].Features = rotatedForms
			}
		}
	}
	return out
}

// continuesCluster reports whether c belongs to the cluster of the
// character before it.
func continuesCluster(c rune) bool {
	return unicode.Is(unicode.M, c) || c == '‍' ||
		unicode.Is(unicode.Variation_Selector, c) || (c >= 0x1f3fb && c <= 0x1f3ff)
}

// hasVerticalForm reports whether the vert feature of the face of r gives
// c another glyph.
func hasVerticalForm(s Shaper, r Run, c rune) bool {
	if r.Face == nil {
		return false
	}
	text := []rune{c}
	probe := Run{
		Text: text, End: 1, Face: r.Face, Size: r.Size, Variations: r.Variations,
		Features: r.Features, Lang: r.Lang, Script: r.Script, Orientation: Upright,
	}
	vertical := s.Shape(probe)
	probe.Features = append(slices.Clip(r.Features), verticalForms...)
	plain := s.Shape(probe)
	return differ(vertical, plain)
}

// hasRotatedForms reports whether face can have rotated glyphs for
// sideways characters.
func hasRotatedForms(face *fonts.Face) bool {
	if face == nil || !face.GoText.HasVerticalMetrics() {
		return false
	}
	_, ok := face.GoText.GSUB.FindFeatureIndex(vrt2Tag)
	return ok
}

// rotatedGlyphs reports whether the vrt2 feature of the face of r gives
// every character of seg another glyph.
func rotatedGlyphs(s Shaper, r Run, seg Segment) bool {
	probe := r
	probe.Start, probe.End, probe.Hyphen, probe.Orientation = seg.Start, seg.End, false, Upright
	probe.Features = append(slices.Clip(r.Features), rotatedForms...)
	rotated := s.Shape(probe)
	probe.Features = append(slices.Clip(r.Features), verticalForms...)
	plain := s.Shape(probe)
	if len(rotated) != seg.End-seg.Start || len(plain) != len(rotated) {
		return false
	}
	for i := range rotated {
		if rotated[i].ID == plain[i].ID {
			return false
		}
	}
	return true
}

// differ reports whether two shapings give different glyphs.
func differ(a, b []Glyph) bool {
	if len(a) != len(b) {
		return true
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			return true
		}
	}
	return false
}

// toLineFrame turns glyphs shaped from top to bottom, at size in 1/1024 px,
// into the frame of their line (see [Glyph]). The shaper places a glyph by
// its vertical origin, which it subtracts from the offsets; it is added back,
// so that the offsets left are only the adjustments of the font.
func toLineFrame(glyphs []Glyph, face *fonts.Face, size int32) {
	mult := float32(size) / float32(face.GoText.Upem())
	for i := range glyphs {
		g := &glyphs[i]
		x, y := face.GoText.GlyphVOrigin(font.GID(g.ID))
		// Scaled like the shaper scales the origin: x is half an advance,
		// scaled twice as large and halved.
		ox := roundf(2*x*mult) / 2
		oy := roundf(y * mult)
		*g = Glyph{
			ID:       g.ID,
			Cluster:  g.Cluster,
			XAdvance: -g.YAdvance,
			YAdvance: g.XAdvance,
			XOffset:  -(g.YOffset + oy),
			YOffset:  g.XOffset + ox,
			flags:    g.flags,
		}
	}
}

// roundf rounds like the shaper: halves go towards positive infinity.
func roundf(v float32) int32 { return int32(math.Floor(float64(v + 0.5))) }
