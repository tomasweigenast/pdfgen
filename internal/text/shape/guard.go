package shape

import (
	"fmt"
	"sync"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Guard returns a shaper that recovers a panic of s. The run it was shaping
// is then laid out as missing glyphs, one .notdef per character, as for text
// the font cannot render, and a warning tells what failed: once for each
// face and reason, not for each run.
func Guard(s Shaper) Shaper {
	g := &guard{shaper: s, warned: map[guardKey]struct{}{}}
	if batch, ok := s.(BatchShaper); ok {
		return &batchGuard{g, batch}
	}
	return g
}

type guard struct {
	shaper Shaper

	mu     sync.Mutex
	warned map[guardKey]struct{}
}

type batchGuard struct {
	*guard
	batch BatchShaper
}

func (g *batchGuard) ShapeBatch(runs []Run, out [][]Glyph) {
	defer func() {
		if recover() != nil {
			// Isolate a failed run and use the usual per-run fallback.
			ShapeBatch(g.guard, runs, out)
		}
	}()
	g.batch.ShapeBatch(runs, out)
}

type guardKey struct {
	face   *fonts.Face
	reason string
}

// Shape implements Shaper.
func (g *guard) Shape(r Run) (glyphs []Glyph) {
	defer func() {
		if p := recover(); p != nil {
			g.warn(r.Face, fmt.Sprint(p))
			glyphs = notdefGlyphs(r)
		}
	}()
	return g.shaper.Shape(r)
}

func (g *guard) warn(face *fonts.Face, reason string) {
	key := guardKey{face, reason}
	g.mu.Lock()
	_, seen := g.warned[key]
	g.warned[key] = struct{}{}
	g.mu.Unlock()
	if seen {
		return
	}
	family := ""
	if face != nil {
		family = face.Family
	}
	logging.Warnf(nil, "Text shaping failed for font %q, its text is shown as .notdef glyphs: %s", family, reason)
}

// notdefGlyphs returns one .notdef glyph for each character of r, with the
// advance of .notdef in the face, and one more for the hyphen of a run that
// has one.
func notdefGlyphs(r Run) []Glyph {
	if r.Face == nil || r.Start >= r.End || r.End > len(r.Text) {
		return nil
	}
	advance := notdefAdvance(r)
	glyphs := make([]Glyph, 0, r.End-r.Start+1)
	var offset int
	var last int32
	for _, c := range r.Text[r.Start:r.End] {
		last = clusterOffset(offset)
		glyphs = append(glyphs, Glyph{Cluster: last, XAdvance: advance})
		offset += utf8.RuneLen(c)
	}
	if r.Hyphen {
		glyphs = append(glyphs, Glyph{Cluster: last, XAdvance: advance})
	}
	return glyphs
}

// notdefAdvance returns the advance of .notdef in 1/1024 px: the vertical
// advance of an upright run is one em, and the face may fail here too, in
// which case half an em is used.
func notdefAdvance(r Run) (advance int32) {
	units := fonts.ToUnits(r.Size)
	if r.Orientation == Upright {
		return units
	}
	defer func() {
		if recover() != nil {
			advance = units / 2
		}
	}()
	return r.Face.HB(units).GlyphHAdvance(0)
}
