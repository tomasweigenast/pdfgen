package fonts

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// Limits of the @font-face fonts that one rendering may load. Each rule of
// a document names its sources, and without them a few kilobytes of rules
// naming a large installed font, or a small WOFF file that inflates to many
// megabytes, would hold gigabytes. Real documents stay far below: a family
// split by unicode-range in many weights has a few hundred rules, and the
// fonts of a document weigh a few megabytes.
var (
	// maxDocumentFontBytes bounds the data of the distinct font sources
	// loaded, once decompressed.
	maxDocumentFontBytes = 256 << 20
	// maxDocumentFontRules bounds the @font-face rules registered.
	maxDocumentFontRules = 4096
	// maxFaceInstances bounds the instances of a variable font made for
	// distinct variation coordinates, each embedded on its own: a text in
	// many weights and sizes, each with its optical size, uses a few
	// dozen.
	maxFaceInstances = 256
)

// errFontBudget is returned for a source that would take a rendering past
// the limits of its fonts.
var errFontBudget = errors.New("the document loads too many fonts")

// ledger counts what the @font-face rules of the current rendering loaded,
// and keeps the sources they loaded, so that the rules sharing a source
// load it once. It is reset when a rendering starts (see Trim) and shared
// by the snapshots of the configuration.
type ledger struct {
	sources map[sourceKey]*loadedSource
	bytes   int
	rules   int
	warned  bool
	// instances keeps the instances made in the rendering, by the ID of
	// the face they are made of.
	instances      map[string][]*Face
	closest        map[string]*Face
	warnedVariants bool
}

// sourceKey names a font source: an installed font, or a URL together with
// the identity of the fetcher that loads it, so that a rule never gets the
// data that another fetcher, with another policy, was allowed to load.
type sourceKey struct {
	local   bool
	name    string
	fetcher any
}

// loadedSource is the result of loading a source: the face parsed from
// it, which the faces of its rules copy, or why it cannot be used.
type loadedSource struct {
	face *Face
	err  error
}

// ruleFace returns a face of the source for one rule. It shares the data
// and the parsed tables of the source, which are read-only, and has its own
// state, like the instances of a variable font (see Face.Instance).
func (s *loadedSource) ruleFace() *Face {
	f := *s.face
	f.GoText = font.NewFace(s.face.GoText.Font)
	f.hb = map[int32]*harfbuzz.Font{}
	f.buffers = newBufferPool()
	return &f
}

func (l *ledger) reset() {
	*l = ledger{sources: map[sourceKey]*loadedSource{}}
}

// closestInstance returns the instance of base made in the rendering whose
// coordinates are the closest to vars, each axis counted in proportion to
// its range, when the rendering already made maxFaceInstances of them. It
// warns once.
func (fc *FontConfiguration) closestInstance(base *Face, key string, vars []font.Variation) *Face {
	l := fc.ledger
	if inst, ok := l.closest[key]; ok {
		return inst
	}
	made := l.instances[base.ID]
	if len(made) < maxFaceInstances {
		return nil
	}
	if !l.warnedVariants {
		l.warnedVariants = true
		logging.Warnf(fc.logger(), "The document asks for too many variations of the font %s: the closest ones are used", logging.Repr(base.Family))
	}
	var best *Face
	bestDistance := math.Inf(1)
	for _, inst := range made {
		if d := variationDistance(base.axes, inst.Variations, vars); d < bestDistance {
			best, bestDistance = inst, d
		}
	}
	// The choice holds for this rendering only: the next one may make the
	// instance itself.
	if l.closest == nil {
		l.closest = map[string]*Face{}
	}
	l.closest[key] = best
	return best
}

// variationDistance measures how far apart two sets of coordinates are,
// each axis in proportion to its range; a missing axis is at its default.
func variationDistance(axes []Axis, a, b []font.Variation) float64 {
	value := func(vars []font.Variation, ax Axis) float64 {
		for _, v := range vars {
			if v.Tag == ax.Tag {
				return float64(v.Value)
			}
		}
		return float64(ax.Default)
	}
	sum := 0.0
	for _, ax := range axes {
		span := float64(ax.Max - ax.Min)
		if span <= 0 {
			continue
		}
		d := (value(a, ax) - value(b, ax)) / span
		sum += d * d
	}
	return sum
}

// madeInstance records an instance made in the rendering.
func (fc *FontConfiguration) madeInstance(base, inst *Face) {
	l := fc.ledger
	if l.instances == nil {
		l.instances = map[string][]*Face{}
	}
	l.instances[base.ID] = append(l.instances[base.ID], inst)
}

// overBudget warns, once per rendering, that the fonts of the document go
// past their limits, and returns errFontBudget.
func (fc *FontConfiguration) overBudget(what string) error {
	l := fc.ledger
	if !l.warned {
		l.warned = true
		logging.Warnf(fc.logger(), "The document loads too many fonts (%s): the other @font-face rules are ignored", what)
	}
	return errFontBudget
}

// source loads the data of a source of an @font-face rule, or returns what
// was loaded for it earlier in the rendering. fetcherID is the identity of
// the fetcher behind fetch (see urls.CacheIdentity); a nil one shares the
// sources loaded through URLs with no other call.
func (fc *FontConfiguration) source(src Source, fetch Fetcher, fetcherID any) *loadedSource {
	l := fc.ledger
	key := sourceKey{local: src.Kind == SourceLocal, name: src.Value}
	switch {
	case key.local:
		key.name = strings.ToLower(src.Value)
	case fetcherID == nil:
		key.fetcher = new(byte)
	default:
		key.fetcher = fetcherID
	}
	if s, ok := l.sources[key]; ok {
		return s
	}
	s := &loadedSource{}
	l.sources[key] = s
	data, err := fc.load(src, fetch)
	if err != nil {
		s.err = err
		return s
	}
	compressed := len(data) >= 4 && (string(data[:4]) == "wOFF" || string(data[:4]) == "wOF2")
	if data, err = Decompress(data); err != nil {
		s.err = err
		return s
	}
	if l.bytes+len(data) > maxDocumentFontBytes {
		s.err = fc.overBudget(fmt.Sprintf("more than %d MiB", maxDocumentFontBytes>>20))
		return s
	}
	l.bytes += len(data)
	face, err := NewFace(data, 0)
	if err == nil {
		// Composite glyphs that use themselves or expand without bound
		// cannot be subset, and viewers given the whole font follow them
		// without end: such a font is not used.
		err = checkComposites(face.loader)
	}
	if err != nil {
		s.err = err
		return s
	}
	face.compressed = compressed
	s.face = face
	return s
}
