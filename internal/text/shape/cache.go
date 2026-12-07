package shape

import (
	"strconv"
	"strings"

	"github.com/go-text/typesetting/language"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// contextLength is how many characters around a run the shaper looks at.
const contextLength = 5

// cacheLimit bounds the characters of the runs a [Cache] keeps.
const cacheLimit = 1 << 16

// Cache is a shaper that keeps the glyphs of the runs it shapes, so a run
// shaped again, with the same characters around it, is not shaped twice.
// The glyphs it returns are shared and must not be modified. A Cache is not
// safe for concurrent use.
type Cache struct {
	shaper Shaper
	runs   map[cacheKey][]Glyph
	// runes counts the characters of the runs kept, and limit bounds it.
	runes, limit int
}

type cacheKey struct {
	face        *fonts.Face
	size        float64
	features    string
	lang        language.Language
	script      language.Script
	rtl, hyphen bool
	// text holds the run with its context, which starts before characters
	// before the run.
	text          string
	before, count int
}

// NewCache returns a cache of the runs shaped by s.
func NewCache(s Shaper) *Cache {
	return &Cache{shaper: s, runs: map[cacheKey][]Glyph{}, limit: cacheLimit}
}

// Shape returns the glyphs of r, shaping it only when a run with the same
// characters and settings was not shaped before.
func (c *Cache) Shape(r Run) []Glyph {
	if r.Face == nil || r.Start >= r.End || r.End > len(r.Text) || len(r.Variations) > 0 {
		return c.shaper.Shape(r)
	}
	from, to := max(r.Start-contextLength, 0), min(r.End+contextLength, len(r.Text))
	key := cacheKey{
		face: r.Face, size: r.Size, features: featuresKey(r.Features),
		lang: r.Lang, script: r.Script, rtl: r.RTL, hyphen: r.Hyphen,
		text: string(r.Text[from:to]), before: r.Start - from, count: r.End - r.Start,
	}
	if glyphs, ok := c.runs[key]; ok {
		return glyphs
	}
	glyphs := c.shaper.Shape(r)
	if c.runes+key.count > c.limit {
		clear(c.runs)
		c.runes = 0
	}
	if key.count <= c.limit {
		c.runs[key] = glyphs
		c.runes += key.count
	}
	return glyphs
}

func featuresKey(features []fonts.Feature) string {
	if len(features) == 0 {
		return ""
	}
	var b strings.Builder
	for _, f := range features {
		b.WriteString(f.Tag)
		b.WriteByte('=')
		b.WriteString(strconv.Itoa(f.Value))
		b.WriteByte(';')
	}
	return b.String()
}
