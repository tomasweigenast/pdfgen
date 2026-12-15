package fonts

import (
	"strconv"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// TJElement is one glyph of a text-showing array, with the adjustments that
// surround it. Both are in thousandths of the font size, positive values
// moving the next glyph to the left (ISO 32000-1 section 9.4.3).
type TJElement struct {
	// CID is the code of the glyph.
	CID uint16
	// Before is an adjustment written as is before the glyph. It carries a
	// glyph's horizontal offset.
	Before float64
	// Adjust is an adjustment after the glyph that makes the glyph advance
	// as the layout wants. It is truncated toward zero, as whole units are
	// precise enough and keep the stream short.
	Adjust float64
}

// AppendTJ appends the content of a TJ array for elements to dst: one hex
// string per run of glyphs, with the adjustments between the strings. It
// appends nothing when there are no elements.
func AppendTJ(dst []byte, elements []TJElement) []byte {
	return appendTJ(dst, elements, false)
}

// appendTJ is [AppendTJ] with codes of one byte when oneByte is set, as the
// fonts of one-byte codes have. A code that does not fit is shown as code 0.
func appendTJ(dst []byte, elements []TJElement, oneByte bool) []byte {
	if len(elements) == 0 {
		return dst
	}
	const hex = "0123456789abcdef"
	dst = append(dst, '<')
	for _, e := range elements {
		if e.Before != 0 {
			dst = append(dst, '>')
			dst = writer.AppendReal(dst, e.Before)
			dst = append(dst, '<')
		}
		if oneByte {
			cid := e.CID
			if cid > 255 {
				cid = 0
			}
			dst = append(dst, hex[cid>>4], hex[cid&15])
		} else {
			dst = append(dst, hex[e.CID>>12], hex[e.CID>>8&15], hex[e.CID>>4&15], hex[e.CID&15])
		}
		if e.Adjust != 0 {
			dst = append(dst, '>')
			dst = strconv.AppendInt(dst, int64(e.Adjust), 10)
			dst = append(dst, '<')
		}
	}
	// An adjustment last leaves an empty string open, which is dropped.
	if dst[len(dst)-1] == '<' {
		return dst[:len(dst)-1]
	}
	return append(dst, '>')
}

// TJ returns the content of a TJ array for elements, ready for
// [stream.Content.ShowText].
func TJ(elements []TJElement) []byte { return AppendTJ(nil, elements) }

// TJBytes is [TJ] for fonts that show one byte per glyph.
func TJBytes(elements []TJElement) []byte { return appendTJ(nil, elements, true) }

// AppendTJBytes is [AppendTJ] for fonts that show one byte per glyph.
func AppendTJBytes(dst []byte, elements []TJElement) []byte { return appendTJ(dst, elements, true) }
