package fonts

import (
	"sync"

	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
	"github.com/tomasweigenast/pdfgen/internal/gotext/harfbuzz"
)

// Limits of what a configuration keeps from the renderings that shared it.
// Each rendering registers the @font-face fonts of its document and
// remembers the faces it resolves and the measures it takes, so that a
// configuration shared by the renderings of many different documents would
// grow with each of them.
const (
	// maxKeptRules bounds the @font-face rules registered.
	maxKeptRules = 256
	// maxKeptFontBytes bounds the data of the @font-face fonts registered.
	maxKeptFontBytes = 64 << 20
	// maxKeptEntries bounds what is remembered of resolving and measuring:
	// the faces found by description and character, the instances of
	// variable fonts, the fallback orders and the measures.
	maxKeptEntries = 1 << 14
	// maxKeptSizes bounds the sizes that a face keeps a HarfBuzz font for.
	maxKeptSizes = 1 << 10
)

// Hold marks that a document laid out with the configuration may still
// draw with it, until release is called: the text of its SVG images is laid
// out when it is drawn, with the @font-face fonts registered when the
// document was laid out, which Trim then keeps. release can be called more
// than once.
func (fc *FontConfiguration) Hold() (release func()) {
	fc.held.Add(1)
	var once sync.Once
	return func() { once.Do(func() { fc.held.Add(-1) }) }
}

// Generation counts the times Trim forgot the @font-face fonts: what was
// made with the fonts of an earlier generation, such as a parsed SVG image
// that registered its own, is not to be reused.
func (fc *FontConfiguration) Generation() uint64 { return fc.generation }

// Trim forgets what earlier renderings added to the configuration when it
// holds more than these limits allow. What was resolved and measured, and
// the faces of the installed fonts opened, are forgotten when they pass
// their limits; the @font-face fonts registered, when they pass theirs and
// no document laid out with the configuration is held (see Hold). The index
// of the installed fonts and the data of the files already read are kept,
// so the faces are found again quickly. Forgetting changes no result: the
// documents laid out before draw as they would have.
//
// Renderings call it before they start, with the configuration locked. It
// reports whether anything was forgotten.
func (fc *FontConfiguration) Trim() bool {
	// The limits of the fonts of a document count from here.
	fc.ledger.reset()
	dropFaces := fc.overFaceLimits() && fc.held.Load() == 0
	if !dropFaces && !fc.overMemoLimits() {
		return false
	}
	if dropFaces {
		fc.faces = map[string][]*registered{}
		fc.rules = map[[16]byte]bool{}
		fc.generation++
	}
	// The faces kept forget their HarfBuzz fonts, which are only used
	// while a run is shaped or measured, with the configuration locked.
	for _, faces := range fc.faces {
		for _, r := range faces {
			if len(r.face.hb) > 0 {
				r.face.hb = map[int32]*harfbuzz.Font{}
			}
		}
	}
	fc.systemSet = map[fontscan.Location]*Face{}
	fc.instances = map[string]*Face{}
	fc.resolved = map[resolveKey]map[rune]*Face{}
	fc.fallbacks = map[fallbackKey][]int{}
	fc.generics = map[string]string{}
	fc.closest = map[closestKey]int{}
	fc.metrics = map[string]Metrics{}
	fc.ratios = map[string]float64{}
	return true
}

// overFaceLimits reports whether the @font-face fonts registered pass their
// limits.
func (fc *FontConfiguration) overFaceLimits() bool {
	if len(fc.rules) > maxKeptRules {
		return true
	}
	bytes := 0
	for _, faces := range fc.faces {
		for _, r := range faces {
			bytes += len(r.face.Raw)
		}
	}
	return bytes > maxKeptFontBytes
}

// overMemoLimits reports whether what was resolved and measured passes its
// limits.
func (fc *FontConfiguration) overMemoLimits() bool {
	entries := len(fc.instances) + len(fc.fallbacks) + len(fc.generics) + len(fc.closest) +
		len(fc.metrics) + len(fc.ratios)
	for _, faces := range fc.resolved {
		entries += 1 + len(faces)
	}
	if entries > maxKeptEntries {
		return true
	}
	sizes := func(f *Face) bool { return len(f.hb) > maxKeptSizes }
	for _, faces := range fc.faces {
		for _, r := range faces {
			if sizes(r.face) {
				return true
			}
		}
	}
	for _, face := range fc.systemSet {
		if sizes(face) {
			return true
		}
	}
	for _, face := range fc.instances {
		if sizes(face) {
			return true
		}
	}
	return false
}
