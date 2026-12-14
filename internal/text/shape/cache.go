package shape

import (
	"encoding/binary"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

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
	batch  *cacheBatch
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
	// upright is set for runs shaped from top to bottom. Sideways runs
	// share the entries of horizontal ones: they are shaped the same.
	upright bool
	// text holds the run with its context, which starts before characters
	// before the run. It is UTF-8 when every character is valid Unicode, and
	// otherwise, with raw set, four bytes per character, which keeps apart
	// the characters that UTF-8 would all turn into U+FFFD.
	text          string
	raw           bool
	before, count int
}

// NewCache returns a cache of the runs shaped by s.
func NewCache(s Shaper) *Cache {
	return &Cache{shaper: s, runs: map[cacheKey][]Glyph{}, limit: cacheLimit}
}

// Shape returns the glyphs of r, shaping it only when a run with the same
// characters and settings was not shaped before.
func (c *Cache) Shape(r Run) []Glyph {
	key, ok := keyForRun(r)
	if !ok {
		return c.shaper.Shape(r)
	}
	if glyphs, ok := c.runs[key]; ok {
		return glyphs
	}
	glyphs := c.shaper.Shape(r)
	c.store(key, glyphs)
	return glyphs
}

func keyForRun(r Run) (cacheKey, bool) {
	if r.Face == nil || r.Start < 0 || r.Start >= r.End || r.End > len(r.Text) || len(r.Variations) > 0 {
		return cacheKey{}, false
	}
	from, to := max(r.Start-contextLength, 0), min(r.End+contextLength, len(r.Text))
	key := cacheKey{
		face: r.Face, size: r.Size, features: featuresKey(r.Features),
		lang: r.Lang, script: r.Script, rtl: r.RTL, hyphen: r.Hyphen, upright: r.Orientation == Upright,
		before: r.Start - from, count: r.End - r.Start,
	}
	key.text, key.raw = runesKey(r.Text[from:to])
	return key, true
}

func (c *Cache) store(key cacheKey, glyphs []Glyph) {
	if c.runes+key.count > c.limit {
		clear(c.runs)
		c.runes = 0
	}
	if key.count <= c.limit {
		c.runs[key] = glyphs
		c.runes += key.count
	}
}

const cacheBatchSize = 16

type cacheBatch struct {
	keys    [cacheBatchSize]cacheKey
	runs    [cacheBatchSize]Run
	glyphs  [cacheBatchSize][]Glyph
	indices [cacheBatchSize]int
	n, size int
}

func (c *Cache) flush(batch *cacheBatch, shaper BatchShaper, out [][]Glyph) {
	if batch.n == 0 {
		return
	}
	shaper.ShapeBatch(batch.runs[:batch.n], batch.glyphs[:batch.n])
	for i, key := range batch.keys[:batch.n] {
		glyphs := batch.glyphs[i]
		out[batch.indices[i]] = glyphs
		c.store(key, glyphs)
	}
	*batch = cacheBatch{}
}

// ShapeBatch shapes consecutive cache misses together. It publishes them
// before a dependent lookup or eviction so the cache has the same contents
// as after a sequence of Shape calls.
func (c *Cache) ShapeBatch(runs []Run, out [][]Glyph) {
	out = out[:len(runs)]
	shaper, ok := c.shaper.(BatchShaper)
	if !ok || len(runs) < 2 {
		for i, run := range runs {
			out[i] = c.Shape(run)
		}
		return
	}
	if c.batch == nil {
		c.batch = new(cacheBatch)
	}
	batch := c.batch
	defer func() { *batch = cacheBatch{} }()
	for i, run := range runs {
		key, cacheable := keyForRun(run)
		if !cacheable {
			c.flush(batch, shaper, out)
			out[i] = c.shaper.Shape(run)
			continue
		}
		if glyphs, found := c.runs[key]; found {
			out[i] = glyphs
			continue
		}
		if slices.Contains(batch.keys[:batch.n], key) {
			c.flush(batch, shaper, out)
			out[i] = c.runs[key]
			continue
		}
		if c.runes+batch.size+key.count > c.limit {
			c.flush(batch, shaper, out)
			out[i] = c.shaper.Shape(run)
			c.store(key, out[i])
			continue
		}
		batch.keys[batch.n], batch.runs[batch.n], batch.indices[batch.n] = key, run, i
		batch.n++
		batch.size += key.count
		if batch.n == len(batch.runs) {
			c.flush(batch, shaper, out)
		}
	}
	c.flush(batch, shaper, out)
}

func runesKey(text []rune) (key string, raw bool) {
	for _, r := range text {
		if !utf8.ValidRune(r) {
			b := make([]byte, 0, 4*len(text))
			for _, r := range text {
				b = binary.LittleEndian.AppendUint32(b, uint32(r))
			}
			return string(b), true
		}
	}
	return string(text), false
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
