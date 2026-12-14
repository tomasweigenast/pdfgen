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
	if err := checkLongCount(longCount, numGlyphs); err != nil {
		return nil, glyphMetrics{}, err
	}
	size := 4*longCount + 2*(numGlyphs-longCount)
	if len(htmxRaw) < size {
		return nil, glyphMetrics{}, nil
	}
	hmtx := glyphMetrics{
		long:     htmxRaw[:4*longCount],
		bearings: htmxRaw[4*longCount : size],
	}
	return &hhea, hmtx, nil
}

// checkLongCount rejects a long metric count that contradicts maxp: more
// long metrics than glyphs, or none at all for a font that has glyphs.
func checkLongCount(longCount, numGlyphs int) error {
	if longCount > numGlyphs {
		return fmt.Errorf("%d long metrics exceed the %d glyphs in maxp", longCount, numGlyphs)
	}
	if longCount == 0 && numGlyphs != 0 {
		return fmt.Errorf("no long metrics for the %d glyphs in maxp", numGlyphs)
	}
	return nil
}

const (
	hheaSize = 36 // size of hhea and vhea headers
	maxpSize = 32 // size of a version 1.0 maxp table
)

// validateMetrics applies the long metric count checks of [loadMetrics]. It
// treats unreadable tables as [loadMetrics] does, and reads only the first
// bytes of the header table, never the metrics themselves.
func validateMetrics(ld *ot.Loader, headerTag, metricsTag ot.Tag, numGlyphs int) error {
	if !ld.TableReadable(metricsTag) {
		return nil
	}
	rawHead, err := ld.TablePrefix(headerTag, hheaSize)
	if err != nil {
		return nil
	}
	hhea, _, err := tables.ParseHhea(rawHead)
	if err != nil {
		return nil
	}
	if err := checkLongCount(int(hhea.NumOfLongMetrics), numGlyphs); err != nil {
		return fmt.Errorf("malformed font tables: %s: %w", headerTag, err)
	}
	return nil
}

func validateLoaderMetrics(ld *ot.Loader, numGlyphs int) error {
	if err := validateMetrics(ld, ot.MustNewTag("hhea"), ot.MustNewTag("hmtx"), numGlyphs); err != nil {
		return err
	}
	return validateMetrics(ld, ot.MustNewTag("vhea"), ot.MustNewTag("vmtx"), numGlyphs)
}

// ValidateMetrics applies to a loader the long metric count checks [NewFont]
// performs, without decoding any table.
func ValidateMetrics(ld *ot.Loader) error {
	raw, err := ld.TablePrefix(ot.MustNewTag("maxp"), maxpSize)
	if err != nil {
		return err
	}
	maxp, _, err := tables.ParseMaxp(raw)
	if err != nil {
		return err
	}
	return validateLoaderMetrics(ld, int(maxp.NumGlyphs))
}

// loadMetrics drops unusable optional tables. A long metric count that
// exceeds maxp, or is zero for a font with glyphs, makes the font malformed.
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
