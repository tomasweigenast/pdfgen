package fonts

import (
	"errors"
	"fmt"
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
