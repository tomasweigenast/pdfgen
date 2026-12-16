package shape

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"log/slog"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Guard returns a shaper that recovers a panic of s. The run it was shaping
// is then laid out as missing glyphs, one .notdef per character, as for text
// the font cannot render, and a warning tells what failed: once for each
// face and reason, not for each run.
//
// The glyphs of such a run are marked with [Glyph.Failed], so that drawing
// them does not warn again for each character.
func Guard(s Shaper) Shaper { return GuardWith(s, nil) }

// maxGuardWarnings bounds the failures a guard tells apart: past it, the
// guard stops warning, so that a shaper failing in endless ways neither
// floods the log nor grows the guard.
const maxGuardWarnings = 64

// GuardWith is Guard with the logger of the warnings given by logger, called
// for each warning: a nil logger or a nil result is logging.Logger.
func GuardWith(s Shaper, logger func() *slog.Logger) Shaper {
	g := &guard{shaper: s, logger: logger, warned: map[guardKey]struct{}{}}
	g.reportFn = g.reportRun
	if batch, ok := s.(BatchShaper); ok {
		return &batchGuard{g, batch}
	}
	return g
}

type guard struct {
	shaper   Shaper
	logger   func() *slog.Logger
	reportFn func(Run, error)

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
	if rs, ok := g.batch.(runReporter); ok {
		rs.shapeBatchReporting(runs, out, g.reportFn)
		return
	}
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
			g.warn(r.Face, p, "its text is shown as .notdef glyphs")
			glyphs = notdefGlyphs(r)
		}
	}()
	if rs, ok := g.shaper.(runReporter); ok {
		return rs.shapeReporting(r, g.reportFn)
	}
	return g.shaper.Shape(r)
}

// runReporter is a shaper that falls back by itself for a run it cannot
// shape, and tells the failure to report instead of warning on its own.
type runReporter interface {
	shapeReporting(r Run, report func(Run, error)) []Glyph
	shapeBatchReporting(runs []Run, out [][]Glyph, report func(Run, error))
}

// reportRun warns of a run that a shaper replaced with another way of
// shaping it.
func (g *guard) reportRun(r Run, err error) {
	g.warnKeyed(r.Face, err, runKey(r), "the run "+describeRun(r)+" falls back from HarfBuzz")
}

// describeRun names r in a warning: its position and a bounded excerpt of
// its text.
func describeRun(r Run) string {
	if r.Start < 0 || r.Start > r.End || r.End > len(r.Text) {
		return "(invalid)"
	}
	const maxRunes = 32
	text := r.Text[r.Start:r.End]
	suffix := ""
	if len(text) > maxRunes {
		text, suffix = text[:maxRunes], "…"
	}
	return fmt.Sprintf("%q%s at %d:%d", string(text), suffix, r.Start, r.End)
}

// runKey identifies the text of r as a whole, not only the excerpt that
// describeRun shows.
func runKey(r Run) string {
	if r.Start < 0 || r.Start > r.End || r.End > len(r.Text) {
		return "(invalid)"
	}
	h := fnv.New64a()
	var b [4]byte
	for _, c := range r.Text[r.Start:r.End] {
		binary.LittleEndian.PutUint32(b[:], uint32(c))
		h.Write(b[:])
	}
	return fmt.Sprintf("%d:%d:%x", r.Start, r.End, h.Sum64())
}

var digits = regexp.MustCompile(`0x[0-9a-fA-F]+|[0-9]+`)

// coarseReason reduces a failure to what stays the same from run to run:
// its type, and the first line of its text without the numbers, which are the
// indexes, lengths and addresses of the failing run.
func coarseReason(failure any) string {
	text := fmt.Sprint(failure)
	line, _, _ := strings.Cut(text, "\n")
	return reflect.TypeOf(failure).String() + ": " + digits.ReplaceAllString(line, "#")
}

func (g *guard) warn(face *fonts.Face, failure any, consequence string) {
	g.warnKeyed(face, failure, "", consequence)
}

// warnKeyed is warn that also tells apart the failures of different runs,
// named by run: each failing run is named once, up to maxGuardWarnings.
func (g *guard) warnKeyed(face *fonts.Face, failure any, run, consequence string) {
	reason := coarseReason(failure)
	if run != "" {
		reason += " @ " + run
	}
	key := guardKey{face, reason}
	g.mu.Lock()
	_, seen := g.warned[key]
	if !seen && len(g.warned) >= maxGuardWarnings {
		seen = true
	} else {
		g.warned[key] = struct{}{}
	}
	g.mu.Unlock()
	if seen {
		return
	}
	family := ""
	if face != nil {
		family = face.Family
	}
	var l *slog.Logger
	if g.logger != nil {
		l = g.logger()
	}
	logging.Warnf(l, "Text shaping failed for font %q, %s: %v", family, consequence, failure)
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
		glyphs = append(glyphs, Glyph{Cluster: last, XAdvance: advance, failed: true, flags: flagUnsafeToBreak | flagUnsafeToConcat})
		offset += utf8.RuneLen(c)
	}
	if r.Hyphen {
		glyphs = append(glyphs, Glyph{Cluster: last, XAdvance: advance, failed: true, flags: flagUnsafeToBreak | flagUnsafeToConcat})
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
	return clampNotdefAdvance(r.Face.HB(units).GlyphHAdvance(0), units)
}

// clampNotdefAdvance returns advance, or half an em when a face gives .notdef
// no width, or a negative one, which would lay the glyphs over each other.
func clampNotdefAdvance(advance, units int32) int32 {
	if advance <= 0 {
		return units / 2
	}
	return advance
}
