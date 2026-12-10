package subset

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// maxCompositeComponents bounds the component references that subsetting
// TrueType glyphs may follow, a component being counted each time a glyph
// uses it, directly or through another composite. The subsetter lists the
// components of each requested glyph recursively without merging repeats, so
// composites nested a few levels deep that each use the next level many
// times expand exponentially: 32 references per level over seven levels make
// 2^35 entries from a font of two kilobytes. Fonts use a handful of
// components per composite and a few levels of nesting (OpenType maxp table,
// maxComponentElements and maxComponentDepth): all the glyphs of large
// TrueType collections together stay under 2^20, an eighth of this.
const maxCompositeComponents = 1 << 23

// errCompositeCycle reports a composite glyph that uses itself, directly or
// through other composites, which the glyf table does not allow.
var errCompositeCycle = errors.New("composite glyph uses itself")

// checkComposites reports an error when the composites among glyphs use
// themselves or expand to more than maxCompositeComponents components. get
// returns the glyf data of a glyph, nil when it has none.
func checkComposites(glyphs []uint16, get func(uint16) []byte) error {
	const visiting = -1
	sizes := map[uint16]int{}
	var expand func(g uint16) (int, error)
	expand = func(g uint16) (int, error) {
		switch n, ok := sizes[g]; {
		case n == visiting && ok:
			return 0, fmt.Errorf("glyph %d: %w", g, errCompositeCycle)
		case ok:
			return n, nil
		}
		data := get(g)
		if len(data) < 10 || int16(binary.BigEndian.Uint16(data)) >= 0 {
			sizes[g] = 1
			return 1, nil
		}
		var c glyfGlyph
		if err := decodeComposite(data[10:], &c); err != nil {
			// The subsetter reports the malformed glyph.
			sizes[g] = 1
			return 1, nil
		}
		sizes[g] = visiting
		n := 1
		for _, comp := range c.components {
			m, err := expand(uint16(comp.glyph))
			if err != nil {
				return 0, err
			}
			n = min(n+m, maxCompositeComponents+1)
		}
		sizes[g] = n
		return n, nil
	}
	total := 0
	for _, g := range glyphs {
		if g == 0 {
			continue // the subsetter does not follow .notdef
		}
		n, err := expand(g)
		if err != nil {
			return err
		}
		if total += n; total > maxCompositeComponents {
			return fmt.Errorf("composite glyphs use more than %d components", maxCompositeComponents)
		}
	}
	return nil
}
