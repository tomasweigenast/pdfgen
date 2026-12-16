package linebreak

import (
	"strings"
	"unicode/utf8"
)

// WordWidths remembers the widths of the segments of text laid out by
// [MinContentWidths], which repeat across the boxes of a document: the same
// words fill the cells of a table. The zero value is ready to use. It is
// not safe for concurrent use.
type WordWidths struct {
	widths map[wordKey]float64
}

type wordKey struct {
	word          string
	style         *Style
	justification float64
}

// maxWordWidths bounds the segments remembered; past it the memory starts
// over.
const maxWordWidths = 1 << 15

// maxWordBytes is the longest segment remembered: longer ones are rare and
// would only hold memory.
const maxWordBytes = 256

func (w *WordWidths) measure(ctx *Context, word string, style *Style, justification float64) float64 {
	key := wordKey{word, style, justification}
	if width, ok := w.widths[key]; ok {
		return width
	}
	width := unwrappedWidth(ctx, word, style, justification)
	if len(word) <= maxWordBytes {
		if w.widths == nil {
			w.widths = make(map[wordKey]float64)
		} else if len(w.widths) >= maxWordWidths {
			clear(w.widths)
		}
		w.widths[key] = width
	}
	return width
}

// unwrappedWidth is the width of text laid out on one line.
func unwrappedWidth(ctx *Context, text string, style *Style, justification float64) float64 {
	layout := newLayout(ctx, style, justification, nil)
	layout.reuse = true
	layout.glyphScratch = &ctx.splitScratch.glyphs
	layout.SetText(text)
	width, _ := LineSize(layout.FirstLine(), style)
	layout.release()
	ctx.splitScratch.glyphs = ctx.splitScratch.glyphs[:0]
	return width
}

// intrinsicEligible tells whether the widths of a text can be measured by
// segments: its lines wrap only at the break opportunities of UAX #14,
// every character is laid out on a horizontal line, and no break inserts a
// hyphen or ends a line by itself.
func intrinsicEligible(text string, style *Style) bool {
	switch style.WhiteSpace {
	case "", "normal":
	default:
		return false
	}
	switch style.Hyphens {
	case "", "manual", "none":
	default:
		return false
	}
	if style.WordBreak != "" && style.WordBreak != "normal" {
		return false
	}
	if style.OverflowWrap == "anywhere" || style.vertical() {
		return false
	}
	for i := 0; i < len(text); {
		c := text[i]
		if c < utf8.RuneSelf {
			if c < ' ' || c == 0x7f {
				return false
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		switch {
		case r == utf8.RuneError && size <= 1:
			return false
		case r == 0xad, r == 0x85, r == 0x2028, r == paragraphSeparator:
			// Soft hyphens, next lines and separators.
			return false
		case r < 0xa0:
			return false
		}
		i += size
	}
	return true
}

// MinContentWidths returns the widths in px of the segments of text between
// the opportunities to break a line, as SplitFirstLine finds them with no
// room on the line: the widths of the lines of text broken at every
// opportunity. The widths are those of each segment laid out on its own,
// without its trailing spaces. ok is false when text or style have breaks
// this does not handle (hyphenation, preserved line breaks, breaking words
// anywhere); the lines have to be split one by one then.
//
// text must be the whole text of a box, and words remembers the widths.
func MinContentWidths(ctx *Context, words *WordWidths, text string, style *Style, justification float64) (widths []float64, ok bool) {
	if !intrinsicEligible(text, style) {
		return nil, false
	}
	layout := newLayout(ctx, style, justification, nil)
	layout.reuse = true
	layout.SetText(text)
	end, next := paragraphBoundary(layout.runes, 0)
	layout.buildAttrs(end, next)
	attrs := layout.attrs
	// SetText may add a zero-width space that is not in text.
	n := utf8.RuneCountInString(layout.source)
	start := 0
	for i := 1; i <= n; i++ {
		if i < n && !attrs[i].lineBreak {
			continue
		}
		segment := text[layout.byteOffset(start):layout.byteOffset(i)]
		// A line loses its trailing spaces, unless the text is only spaces.
		if trimmed := strings.TrimRight(segment, " "); trimmed != "" || i < n {
			segment = trimmed
		}
		widths = append(widths, words.measure(ctx, segment, style, justification))
		start = i
	}
	if len(widths) == 0 {
		widths = append(widths, 0)
	}
	return widths, true
}

// MaxContentWidth returns the width in px of text laid out on one line. ok
// is false when text has preserved line breaks.
func MaxContentWidth(ctx *Context, text string, style *Style, justification float64) (width float64, ok bool) {
	if !intrinsicEligible(text, style) {
		return 0, false
	}
	return unwrappedWidth(ctx, text, style, justification), true
}
