package linebreak

import (
	"github.com/tomasweigenast/pdfgen/internal/gotext/bidi"
	"github.com/tomasweigenast/pdfgen/internal/gotext/segmenter"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/hyphen"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// Context holds the fonts, shaper, hyphenation dictionaries and scratch
// space shared by text layouts in a document. It is not safe for concurrent use.
type Context struct {
	Fonts  *fonts.FontConfiguration
	Shaper shape.Shaper

	hyphenators    map[hyphenatorKey]*hyphen.Hyphenator
	charWidths     map[faceSize]int
	bidiParagraph  bidi.Paragraph
	splitScratch   splitScratch
	unwrappedBatch *unwrappedBatch
	breakSegmenter segmenter.Segmenter
	drawnLines     *drawnLines
	paragraphs     *paragraphCache
	// cachedShaper is the cache NewContextShaper puts in Shaper, and
	// rawShaper the shaper it wraps, which shapes long paragraph items
	// that would only flush the cache.
	cachedShaper, rawShaper shape.Shaper
}

// Keep recently drawn lines available when a caller reuses a layout, as
// SVG does for repeated letters. Earlier lines can be collected while a
// document is being drawn even if its boxes still reference their layouts.
type drawnLines struct {
	lines [256]*Line
	next  int
}

func (c *Context) keepDrawnLine(line *Line) {
	if c.drawnLines == nil {
		c.drawnLines = new(drawnLines)
	}
	cache := c.drawnLines
	if old := cache.lines[cache.next]; old != nil && old.layout.line == old {
		old.layout.line, old.layout.built = nil, false
	}
	cache.lines[cache.next] = line
	cache.next = (cache.next + 1) % len(cache.lines)
}

type hyphenatorKey struct {
	lang          string
	before, after int
}

type faceSize struct {
	face *fonts.Face
	size int32
}

// NewContext returns a context laying out text with the fonts of fc and the
// automatic shaper (see [ResolveShaper]).
func NewContext(fc *fonts.FontConfiguration) *Context {
	return NewContextShaper(fc, nil)
}

// hyphenator returns the dictionary for a language, or nil when there is
// none.
func (c *Context) hyphenator(lang string, before, after int) *hyphen.Hyphenator {
	key := hyphenatorKey{lang, before, after}
	if h, ok := c.hyphenators[key]; ok {
		return h
	}
	h, err := hyphen.New(lang, before, after)
	if err != nil {
		h = nil
	}
	c.hyphenators[key] = h
	return h
}
