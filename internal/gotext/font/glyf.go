// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
)

// glyfTable gives access to the glyphs of a 'glyf' table.
//
// Decoding every glyph when a font is loaded costs time and memory
// proportional to the size of the font (tens of megabytes for CJK fonts),
// even when only a few glyphs are ever drawn. glyfTable instead checks the
// whole table when it is loaded, without allocating, and decodes a glyph the
// first time it is used. The decoded glyph is kept, so each glyph is decoded
// once (or a few times under concurrent first use).
//
// The check accepts exactly the tables [tables.ParseGlyf] accepts, so a font
// with a malformed glyph still loads without any 'glyf' outline.
type glyfTable struct {
	data []byte
	loca []uint32 // one offset per glyph, plus the end of the last glyph; nil without a valid table

	// cache is shared by all the Faces of a Font, which may be used
	// concurrently, hence the atomic access.
	cache *glyfCache
}

type glyfCache struct {
	once   sync.Once
	glyphs []atomic.Pointer[tables.Glyph]
}

// newGlyfTable checks the loca offsets and every glyph of the glyf data, and
// returns an error if and only if [tables.ParseGlyf] does.
func newGlyfTable(data []byte, loca []uint32) (glyfTable, error) {
	if len(loca) == 0 {
		return glyfTable{}, errors.New("invalid loca offsets: missing end offset")
	}
	for i := 0; i+1 < len(loca); i++ {
		start, end := loca[i], loca[i+1]
		if start > end || uint64(end) > uint64(len(data)) {
			return glyfTable{}, fmt.Errorf("invalid loca offsets for glyph %d: [%d, %d] (glyf length %d)", i, start, end, len(data))
		}
		if start == end {
			continue
		}
		if _, err := checkGlyph(data[start:end]); err != nil {
			return glyfTable{}, fmt.Errorf("invalid glyph %d: %s", i, err)
		}
	}
	return glyfTable{data: data, loca: loca, cache: new(glyfCache)}, nil
}

// present reports whether the font has a valid 'glyf' table, possibly
// without glyphs.
func (g glyfTable) present() bool { return g.loca != nil }

// len returns the number of glyphs, or 0 without a valid 'glyf' table.
func (g glyfTable) len() int {
	if len(g.loca) == 0 {
		return 0
	}
	return len(g.loca) - 1
}

// glyph returns the decoded glyph gid, which must be less than g.len().
// A glyph without outline is returned empty.
func (g glyfTable) glyph(gid tables.GlyphID) tables.Glyph {
	c := g.cache
	c.once.Do(func() { c.glyphs = make([]atomic.Pointer[tables.Glyph], g.len()) })
	if cached := c.glyphs[gid].Load(); cached != nil {
		return *cached
	}
	var out tables.Glyph
	if start, end := g.loca[gid], g.loca[gid+1]; start != end {
		// newGlyfTable has checked the glyph, so this does not fail.
		out, _, _ = tables.ParseGlyph(g.data[start:end])
	}
	c.glyphs[gid].Store(&out)
	return out
}

// pointCount returns pointNumbersCount(g.glyph(gid)) without decoding the
// glyph: the number of points of a simple glyph, or of components of a
// composite one. gid must be less than g.len().
func (g glyfTable) pointCount(gid tables.GlyphID) int {
	start, end := g.loca[gid], g.loca[gid+1]
	if start == end {
		return 0
	}
	n, _ := checkGlyph(g.data[start:end])
	return n
}

// checkGlyph returns the error [tables.ParseGlyph] would return for src, and
// otherwise the number of points of the glyph (simple) or of its components
// (composite), as pointNumbersCount, without allocating.
func checkGlyph(src []byte) (int, error) {
	if len(src) < 10 {
		return 0, fmt.Errorf("EOF: expected length: 10, got %d", len(src))
	}
	contours := int16(binary.BigEndian.Uint16(src))
	if contours < 0 {
		return checkCompositeGlyph(src[10:])
	}
	return checkSimpleGlyph(src[10:], int(contours))
}

// see [tables.ParseSimpleGlyph]
func checkSimpleGlyph(src []byte, contours int) (int, error) {
	n := 2 * contours
	if len(src) < n+2 {
		return 0, fmt.Errorf("EOF: expected length: %d, got %d", n+2, len(src))
	}
	n += 2 + int(binary.BigEndian.Uint16(src[n:]))
	if len(src) < n {
		return 0, fmt.Errorf("EOF: expected length: %d, got %d", n, len(src))
	}
	if contours == 0 {
		return 0, nil
	}
	prev := binary.BigEndian.Uint16(src)
	for i := 1; i < contours; i++ {
		end := binary.BigEndian.Uint16(src[2*i:])
		if end <= prev {
			return 0, errors.New("invalid simple glyph: endPtsOfContours is not increasing")
		}
		prev = end
	}
	numPoints := int(prev) + 1

	// same walk as SimpleGlyph.parsePoints
	const (
		repeatFlag                    = 0x08
		xShortVector                  = 0x02
		xIsSameOrPositiveXShortVector = 0x10
		yShortVector                  = 0x04
		yIsSameOrPositiveYShortVector = 0x20
	)
	src = src[n:]
	var coordinatesLength, cursor int
	for i := 0; i < numPoints; i++ {
		if len(src) <= cursor {
			return 0, errors.New("invalid simple glyph data flags (EOF)")
		}
		flag := src[cursor]
		cursor++

		local := 0
		if flag&xShortVector != 0 {
			local = 1
		} else if flag&xIsSameOrPositiveXShortVector == 0 {
			local = 2
		}
		if flag&yShortVector != 0 {
			local++
		} else if flag&yIsSameOrPositiveYShortVector == 0 {
			local += 2
		}

		if flag&repeatFlag != 0 {
			if len(src) <= cursor {
				return 0, errors.New("invalid simple glyph data flags (EOF)")
			}
			repeatCount := int(src[cursor])
			cursor++
			if i+repeatCount+1 > numPoints {
				repeatCount = numPoints - i - 1
			}
			i += repeatCount
			local += repeatCount * local
		}
		coordinatesLength += local
	}
	if L := len(src) - cursor; L < coordinatesLength {
		return 0, fmt.Errorf("EOF: expected length: %d, got %d", coordinatesLength, L)
	}
	return numPoints, nil
}

// see [tables.CompositeGlyph] parsing
func checkCompositeGlyph(src []byte) (int, error) {
	const (
		arg1And2AreWords   = 1 << 0
		weHaveAScale       = 1 << 3
		moreComponents     = 1 << 5
		weHaveAnXAndYScale = 1 << 6
		weHaveATwoByTwo    = 1 << 7
		weHaveInstructions = 1 << 8
	)
	var (
		flags      uint16
		components int
	)
	for do := true; do; do = flags&moreComponents != 0 {
		if L := len(src); L < 4 {
			return 0, fmt.Errorf("EOF: expected length: %d, got %d", 4, L)
		}
		flags = binary.BigEndian.Uint16(src)
		size := 6
		if flags&arg1And2AreWords != 0 {
			size = 8
		}
		switch {
		case flags&weHaveAScale != 0:
			size += 2
		case flags&weHaveAnXAndYScale != 0:
			size += 4
		case flags&weHaveATwoByTwo != 0:
			size += 8
		}
		if L := len(src); L < size {
			return 0, fmt.Errorf("EOF: expected length: %d, got %d", size, L)
		}
		src = src[size:]
		components++
	}
	if flags&weHaveInstructions != 0 {
		if L := len(src); L < 2 {
			return 0, fmt.Errorf("EOF: expected length: 2, got %d", L)
		}
		if L, E := len(src), 2+int(binary.BigEndian.Uint16(src)); L < E {
			return 0, fmt.Errorf("EOF: expected length: %d, got %d", E, L)
		}
	}
	return components, nil
}
