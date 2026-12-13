// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import (
	"encoding/binary"
	"fmt"

	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
)

// glyphMetrics keeps the owned bytes of hmtx or vmtx and decodes a record
// only when its advance or bearing is requested.
type glyphMetrics struct {
	long, bearings []byte
}

func (m glyphMetrics) IsEmpty() bool { return len(m.long) == 0 }

func (m glyphMetrics) Advance(gid gID) uint16 {
	index := int(gid)
	count := len(m.long) / 4
	if index < count {
		return binary.BigEndian.Uint16(m.long[4*index:])
	}
	if index-count < len(m.bearings)/2 {
		return binary.BigEndian.Uint16(m.long[len(m.long)-4:])
	}
	return 0
}

func (m glyphMetrics) SideBearing(gid gID) int16 {
	index := int(gid)
	count := len(m.long) / 4
	if index < count {
		return int16(binary.BigEndian.Uint16(m.long[4*index+2:]))
	}
	if index-count < len(m.bearings)/2 {
		return int16(binary.BigEndian.Uint16(m.bearings[2*(index-count):]))
	}
	return 0
}

func loadHVtmx(hheaRaw, htmxRaw []byte, numGlyphs int) (*tables.Hhea, glyphMetrics, error) {
	hhea, _, err := tables.ParseHhea(hheaRaw)
	if err != nil {
		return nil, glyphMetrics{}, nil
	}

	longCount := int(hhea.NumOfLongMetrics)
	if longCount > numGlyphs {
		return nil, glyphMetrics{}, fmt.Errorf("%d long metrics exceed the %d glyphs in maxp", longCount, numGlyphs)
	}
	size := 4*longCount + 2*(numGlyphs-longCount)
	if len(htmxRaw) < size || (longCount == 0 && numGlyphs != 0) {
		return nil, glyphMetrics{}, nil
	}
	hmtx := glyphMetrics{
		long:     htmxRaw[:4*longCount],
		bearings: htmxRaw[4*longCount : size],
	}
	return &hhea, hmtx, nil
}

// loadMetrics drops unusable optional tables. A long metric count that
// exceeds maxp makes the font malformed.
func loadMetrics(ld *ot.Loader, headerTag, metricsTag ot.Tag, numGlyphs int) (*tables.Hhea, glyphMetrics, error) {
	rawHead, err := ld.RawTable(headerTag)
	if err != nil {
		return nil, glyphMetrics{}, nil
	}
	rawMetrics, err := ld.RawTable(metricsTag)
	if err != nil {
		return nil, glyphMetrics{}, nil
	}
	header, metrics, err := loadHVtmx(rawHead, rawMetrics, numGlyphs)
	if err != nil {
		return nil, glyphMetrics{}, fmt.Errorf("malformed font tables: %s: %w", headerTag, err)
	}
	return header, metrics, nil
}
