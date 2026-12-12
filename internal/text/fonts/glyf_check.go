package fonts

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// maxCompositeComponents bounds the component references of the composite
// glyphs of a TrueType font, a component counted each time a glyph uses it,
// directly or through another composite. Composites nested a few levels deep
// that each use the next level many times expand exponentially: 32
// references per level over eight levels make 2^35 references from a font of
// two kilobytes, which subsetters and viewers follow without end. Fonts use a
// handful of components per composite and a few levels of nesting (OpenType
// maxp table, maxComponentElements and maxComponentDepth): the installed
// fonts of a desktop system stay under 2^20 for all of their glyphs, an
// eighth of this. The same bound applies when the font is subset.
const maxCompositeComponents = 1 << 23

// errComposites reports composite glyphs that use themselves, which the glyf
// table does not allow, or that expand past maxCompositeComponents.
var errComposites = errors.New("composite glyphs")

// Flags of a component of a composite glyph (OpenType glyf table).
const (
	compArgsAreWords = 0x0001
	compHaveScale    = 0x0008
	compMore         = 0x0020
	compXYScale      = 0x0040
	compTwoByTwo     = 0x0080
)

// checkComposites returns an error wrapping errComposites when the composite
// glyphs of a TrueType font use themselves or expand past
// maxCompositeComponents. Fonts without glyf outlines, and tables too short
// to read, pass: the parsers report those.
func checkComposites(ld *opentype.Loader) error {
	head, err1 := ld.RawTable(opentype.MustNewTag("head"))
	maxp, err2 := ld.RawTable(opentype.MustNewTag("maxp"))
	loca, err3 := ld.RawTable(opentype.MustNewTag("loca"))
	glyf, err4 := ld.RawTable(opentype.MustNewTag("glyf"))
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || len(head) < 54 || len(maxp) < 6 {
		return nil
	}
	long := binary.BigEndian.Uint16(head[50:]) != 0
	count := int(binary.BigEndian.Uint16(maxp[4:]))
	glyph := func(g int) []byte {
		var start, end int
		if long {
			if 4*g+8 > len(loca) {
				return nil
			}
			start, end = int(binary.BigEndian.Uint32(loca[4*g:])), int(binary.BigEndian.Uint32(loca[4*g+4:]))
		} else {
			if 2*g+4 > len(loca) {
				return nil
			}
			start, end = 2*int(binary.BigEndian.Uint16(loca[2*g:])), 2*int(binary.BigEndian.Uint16(loca[2*g+2:]))
		}
		if start < 0 || start > end || end > len(glyf) {
			return nil
		}
		return glyf[start:end]
	}

	const visiting = -1
	sizes := make([]int, count) // 0: not seen yet
	var expand func(g int) (int, error)
	expand = func(g int) (int, error) {
		switch sizes[g] {
		case visiting:
			return 0, fmt.Errorf("%w: glyph %d uses itself", errComposites, g)
		case 0:
		default:
			return sizes[g], nil
		}
		data := glyph(g)
		if len(data) < 10 || int16(binary.BigEndian.Uint16(data)) >= 0 {
			sizes[g] = 1
			return 1, nil
		}
		sizes[g] = visiting
		n := 1
		for b := data[10:]; len(b) >= 4; {
			flags, component := binary.BigEndian.Uint16(b), int(binary.BigEndian.Uint16(b[2:]))
			if component < count {
				m, err := expand(component)
				if err != nil {
					return 0, err
				}
				n = min(n+m, maxCompositeComponents+1)
			}
			skip := 4 + 2
			if flags&compArgsAreWords != 0 {
				skip += 2
			}
			switch {
			case flags&compHaveScale != 0:
				skip += 2
			case flags&compXYScale != 0:
				skip += 4
			case flags&compTwoByTwo != 0:
				skip += 8
			}
			if flags&compMore == 0 || skip > len(b) {
				break
			}
			b = b[skip:]
		}
		sizes[g] = n
		return n, nil
	}
	total := 0
	for g := range count {
		n, err := expand(g)
		if err != nil {
			return err
		}
		if total += n; total > maxCompositeComponents {
			return fmt.Errorf("%w: more than %d component references", errComposites, maxCompositeComponents)
		}
	}
	return nil
}
