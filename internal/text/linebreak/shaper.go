package linebreak

import (
	"fmt"
	"log/slog"
	"os"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/hyphen"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// Names of the shapers, as the Shaper option and the --shaper flag spell them.
const (
	ShaperAuto     = ""
	ShaperHarfBuzz = "harfbuzz"
	ShaperGoText   = "gotext"
)

// shaperEnv is a switch for the tests: it makes the automatic choice the
// shaper it names, so that a whole test suite runs with either shaper. It is
// read only by test binaries, so that a program never depends on it. An
// explicit choice is never changed by it, and a value it cannot honor is
// ignored.
const shaperEnv = "PDFGEN_TEST_SHAPER"

// testSwitch returns the value of the test switch, empty outside tests.
func testSwitch() string {
	if !testing.Testing() {
		return ""
	}
	return os.Getenv(shaperEnv)
}

// ResolveShaper returns the shaper that name asks for: HarfBuzz when it is
// compiled in, or GoText, for the automatic choice. The error says that the
// name is unknown, or that HarfBuzz is not available in this build.
func ResolveShaper(name string) (shape.Shaper, error) {
	switch name {
	case ShaperAuto:
		switch testSwitch() {
		case ShaperGoText:
			return shape.GoText{}, nil
		case ShaperHarfBuzz:
			if harfbuzz.Available() {
				return shape.HarfBuzz{}, nil
			}
			return shape.GoText{}, nil
		}
		if harfbuzz.Available() {
			return shape.HarfBuzz{}, nil
		}
		return shape.GoText{}, nil
	case ShaperHarfBuzz:
		if !harfbuzz.Available() {
			return nil, fmt.Errorf("shaper %q is not available: this build of pdfgen was made without cgo; use %q or %q",
				name, ShaperGoText, ShaperAuto)
		}
		return shape.HarfBuzz{}, nil
	case ShaperGoText:
		return shape.GoText{}, nil
	}
	return nil, fmt.Errorf("invalid shaper %q: choose from auto, %s, %s", name, ShaperHarfBuzz, ShaperGoText)
}

// NewContextShaper returns a context laying out text with the fonts of fc
// and the shaper s, which is cached and guarded against panics. A nil s
// is the automatic choice.
func NewContextShaper(fc *fonts.FontConfiguration, s shape.Shaper) *Context {
	if s == nil {
		s, _ = ResolveShaper(ShaperAuto)
	}
	// The warnings of the guard go to the logger of the rendering, which the
	// font configuration carries.
	var logger func() *slog.Logger
	if fc != nil {
		logger = fc.Logger
	}
	raw := shape.GuardWith(s, logger)
	cached := shape.NewCache(raw)
	return &Context{
		Fonts:        fc,
		Shaper:       cached,
		cachedShaper: cached,
		rawShaper:    raw,
		hyphenators:  map[hyphenatorKey]*hyphen.Hyphenator{},
		charWidths:   map[faceSize]int{},
	}
}
