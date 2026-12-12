package fonts

import (
	"encoding/binary"
	"math"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// Spec holds the computed properties that select and shape the font of a
// run of text. It is the input of the measures that depend on the font of a
// style: the strut and the size of font-relative units.
type Spec struct {
	// Font is the font-family, font-weight, font-style, font-stretch,
	// font-size and font-variation-settings.
	Font Description
	// Features are font-kerning, the font-variant longhands and
	// font-feature-settings.
	Features FeatureStyle
	// Lang is the language of the element, empty when unknown.
	Lang string
	// LanguageOverride is font-language-override.
	LanguageOverride props.KeywordOrString
}

// Language returns the language used to select and shape the font.
func (s Spec) Language() string { return Language(s.LanguageOverride, s.Lang) }

// FontFeatures returns the OpenType features the spec turns on or off.
func (s Spec) FontFeatures() []Feature { return Features(s.Features) }

// appendKey appends to dst a key that identifies the font a spec selects,
// whatever its size. The language takes the place of lang and
// font-language-override, which only matter through it. Kerning is left
// out: the measures are taken on one glyph.
//
// Every string and list is prefixed with its length, so separators inside
// family names, keywords or tags cannot make two specs share a key.
func (s Spec) appendKey(dst []byte) []byte {
	d, f := s.Font, s.Features
	dst = binary.AppendUvarint(dst, uint64(len(d.Families)))
	for _, name := range d.Families {
		dst = appendKeyString(dst, name)
	}
	dst = binary.AppendVarint(dst, int64(d.Weight))
	dst = appendKeyString(dst, d.Style)
	dst = appendKeyString(dst, d.Stretch)
	dst = appendKeySettings(dst, d.Variations)
	dst = appendKeyKeywords(dst, f.Ligatures)
	dst = appendKeyString(dst, string(f.Position))
	dst = appendKeyString(dst, string(f.Caps))
	dst = appendKeyKeywords(dst, f.Numeric)
	dst = appendKeyString(dst, string(f.Alternates))
	dst = appendKeyKeywords(dst, f.EastAsian)
	dst = appendKeySettings(dst, f.Settings)
	return appendKeyString(dst, s.Language())
}

func appendKeyString(dst []byte, s string) []byte {
	return append(binary.AppendUvarint(dst, uint64(len(s))), s...)
}

func appendKeyKeywords(dst []byte, words props.Keywords) []byte {
	dst = binary.AppendUvarint(dst, uint64(len(words)))
	for _, w := range words {
		dst = appendKeyString(dst, string(w))
	}
	return dst
}

// appendKeySettings keeps apart settings without items and settings with an
// empty list of them.
func appendKeySettings(dst []byte, settings props.FontSettings) []byte {
	var flags byte
	if settings.Normal {
		flags |= 1
	}
	if settings.Items == nil {
		flags |= 2
	}
	dst = append(dst, flags)
	dst = binary.AppendUvarint(dst, uint64(len(settings.Items)))
	for _, item := range settings.Items {
		dst = appendKeyString(dst, item.Tag)
		dst = binary.LittleEndian.AppendUint64(dst, math.Float64bits(item.Value))
	}
	return dst
}

// keyBuffer is the room most keys fit in without a heap allocation.
const keyBuffer = 256

// LineHeight is the computed value of line-height, resolved to what a strut
// needs.
type LineHeight struct {
	// Normal is true for the normal keyword, which uses the metrics of the
	// font.
	Normal bool
	// Number is true when Value multiplies the font size; otherwise Value
	// is a length in px.
	Number bool
	Value  float64
}

// Used returns the line height in px for a font size, or nil for normal.
func (l LineHeight) Used(fontSize float64) *float64 {
	if l.Normal {
		return nil
	}
	v := l.Value
	if l.Number {
		v *= fontSize
	}
	return &v
}

// Strut returns the height of a line box for the font of a spec and the
// position of its baseline from the top (CSS 2.1 §10.8.1). A normal
// line-height gives the height of the font, which is measured on the first
// font available for a space.
//
// Metrics are kept per font and size, so styles that only differ in
// line-height measure the font once.
func (fc *FontConfiguration) Strut(s Spec, lineHeight LineHeight) (height, baseline float64) {
	size := s.Font.Size
	if size == 0 {
		return 0, 0
	}
	return fc.fontMetrics(s).Strut(lineHeight.Used(size))
}

func (fc *FontConfiguration) fontMetrics(s Spec) Metrics {
	var storage [keyBuffer]byte
	key := binary.LittleEndian.AppendUint64(storage[:0], math.Float64bits(s.Font.Size))
	key = s.appendKey(key)
	if m, ok := fc.metrics[string(key)]; ok {
		return m
	}
	var m Metrics
	if face := fc.Query(s.Font, s.Language(), ' '); face != nil {
		m = face.Metrics(s.Font.Size)
	}
	fc.metrics[string(key)] = m
	return m
}

// CharacterRatio returns the size of a font-relative unit ("ex", "cap",
// "ic" or "ch") as a fraction of the font size, for the font of a spec. The
// size of the spec is ignored: the measure is taken at a large size, with
// the character searched through the families like any other, so a font
// without it is replaced by a fallback font. Other units give 0.
func (fc *FontConfiguration) CharacterRatio(s Spec, unit string) float64 {
	r, ok := RatioCharacter(unit)
	if !ok {
		return 0
	}
	var storage [keyBuffer]byte
	key := s.appendKey(appendKeyString(storage[:0], unit))
	if v, ok := fc.ratios[string(key)]; ok {
		return v
	}
	d := s.Font
	d.Size = ratioSize
	v := 0.5
	if face := fc.Query(d, s.Language(), r); face != nil {
		v = face.CharacterRatio(unit, s.Language(), s.FontFeatures())
	}
	fc.ratios[string(key)] = v
	return v
}
