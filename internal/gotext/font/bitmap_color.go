// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import (
	"encoding/binary"
	"errors"
	"slices"

	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
)

const (
	maxColorBitmapTable   = 512 << 20
	maxColorLocationTable = 8 << 20
	maxBitmapRecord       = 16 << 20
	maxSbixStrikes        = 1024
)

var (
	errBitmapBounds  = errors.New("invalid bitmap record bounds")
	errMissingBitmap = errors.New("missing bitmap glyph")
)

type sbixStrike struct {
	Ppem    uint16
	data    []byte
	offsets []byte // Big-endian offsets, including the end of the last glyph.
}

func loadSbix(ld *ot.Loader, glyphs int) (sbix, error) {
	data, err := ld.TableSnapshot(ot.MustNewTag("sbix"), maxColorBitmapTable)
	if err != nil {
		return nil, err
	}
	return parseSbixStrikes(data, glyphs)
}

func parseSbixStrikes(data []byte, glyphs int) (sbix, error) {
	if len(data) < 8 {
		return nil, errBitmapBounds
	}
	count := binary.BigEndian.Uint32(data[4:])
	if count > maxSbixStrikes || count > uint32((len(data)-8)/4) {
		return nil, errBitmapBounds
	}
	dirSize := uint32(8 + 4*count)
	indexSize := uint32(4 + 4*(glyphs+1))
	strikes := make(sbix, count)
	for i := range strikes {
		start := binary.BigEndian.Uint32(data[8+4*i:])
		end := uint32(len(data))
		if i+1 < len(strikes) {
			end = binary.BigEndian.Uint32(data[12+4*i:])
		}
		if start < dirSize || end > uint32(len(data)) || uint64(start)+uint64(indexSize) > uint64(end) {
			return nil, errBitmapBounds
		}
		strike := data[start:end:end]
		offsets := strike[4:indexSize]
		prev := indexSize
		for j := 0; j < len(offsets); j += 4 {
			next := binary.BigEndian.Uint32(offsets[j:])
			if next < prev || next > uint32(len(strike)) {
				return nil, errBitmapBounds
			}
			prev = next
		}
		strikes[i] = sbixStrike{Ppem: binary.BigEndian.Uint16(strike), data: strike, offsets: offsets}
	}
	return strikes, nil
}

func (s *sbixStrike) glyph(gid gID) (tables.BitmapGlyphData, error) {
	// Keep the same depth limit used for duplicate glyphs in the font.
	const maxDupeLinks = 9
	var visited [maxDupeLinks + 1]gID
	for depth := range visited {
		i := 4 * int(gid)
		if i+8 > len(s.offsets) {
			return tables.BitmapGlyphData{}, errMissingBitmap
		}
		start := binary.BigEndian.Uint32(s.offsets[i:])
		end := binary.BigEndian.Uint32(s.offsets[i+4:])
		if start == end {
			return tables.BitmapGlyphData{}, errMissingBitmap
		}
		if size := end - start; size < 8 || size > maxBitmapRecord {
			return tables.BitmapGlyphData{}, errBitmapBounds
		}
		record, _, err := tables.ParseBitmapGlyphData(s.data[start:end:end])
		if err != nil {
			return tables.BitmapGlyphData{}, err
		}
		switch record.GraphicType {
		case 0:
			return tables.BitmapGlyphData{}, errMissingBitmap
		case dupe:
			if len(record.Data) < 2 {
				return tables.BitmapGlyphData{}, errBitmapBounds
			}
			visited[depth] = gid
			gid = binary.BigEndian.Uint16(record.Data)
			if slices.Contains(visited[:depth+1], gid) {
				return tables.BitmapGlyphData{}, errors.New("cyclic sbix duplicate glyph")
			}
		default:
			return record, nil
		}
	}
	return tables.BitmapGlyphData{}, errors.New("sbix duplicate glyph chain exceeds limit")
}

func loadColorBitmap(ld *ot.Loader, tagLoc, tagData ot.Tag) (bitmap, error) {
	loc, err := ld.TableSnapshot(tagLoc, maxColorLocationTable)
	if err != nil {
		return nil, err
	}
	data, err := ld.TableSnapshot(tagData, maxColorBitmapTable)
	if err != nil {
		return nil, err
	}
	return parseColorBitmap(loc, data)
}

func parseColorBitmap(loc, data []byte) (bitmap, error) {
	if len(loc) < 8 || binary.BigEndian.Uint32(loc[4:]) > uint32((len(loc)-8)/48) {
		return nil, errBitmapBounds
	}
	index, _, err := tables.ParseCBLC(loc)
	if err != nil {
		return nil, err
	}
	return buildBitmap(index, data, newColorBitmapSubtable)
}

type colorBitmapIndex struct {
	data   []byte
	header tables.IndexSubHeader
}

func newColorBitmapSubtable(header tables.BitmapSubtable, data []byte) (bitmapSubtable, error) {
	if uint64(header.ImageDataOffset) > uint64(len(data)) {
		return bitmapSubtable{}, errBitmapBounds
	}
	return bitmapSubtable{
		first:       header.FirstGlyph,
		last:        header.LastGlyph,
		imageFormat: header.ImageFormat,
		index:       colorBitmapIndex{data: data[header.ImageDataOffset:], header: header.IndexSubHeader},
	}, nil
}

func (idx colorBitmapIndex) imageFor(gid, first, last gID) *bitmapImage {
	if gid < first || gid > last {
		return nil
	}
	i := int(gid - first)
	var start, end uint64
	switch index := idx.header.IndexData.(type) {
	case tables.IndexData1:
		start, end = uint64(index.SbitOffsets[i]), uint64(index.SbitOffsets[i+1])
	case tables.IndexData3:
		start, end = uint64(index.SbitOffsets[i]), uint64(index.SbitOffsets[i+1])
	case tables.IndexData4:
		for j, pair := range index.GlyphArray[:len(index.GlyphArray)-1] {
			if pair.GlyphID == gid {
				return idx.variableImage(uint64(pair.SbitOffset), uint64(index.GlyphArray[j+1].SbitOffset))
			}
		}
		return nil
	case tables.IndexData2:
		return idx.fixedImage(i, index.ImageSize, index.BigMetrics.SmallGlyphMetrics)
	case tables.IndexData5:
		j, ok := slices.BinarySearch(index.GlyphIdArray, gid)
		if !ok {
			return nil
		}
		return idx.fixedImage(j, index.ImageSize, index.BigMetrics.SmallGlyphMetrics)
	default:
		return nil
	}
	return idx.variableImage(start, end)
}

func (idx colorBitmapIndex) record(start, end uint64) []byte {
	if start >= end || end > uint64(len(idx.data)) || end-start > maxBitmapRecord {
		return nil
	}
	return idx.data[start:end:end]
}

func (idx colorBitmapIndex) variableImage(start, end uint64) *bitmapImage {
	raw := idx.record(start, end)
	if raw == nil {
		return nil
	}
	// Check length fields before the parser converts them to int.
	switch idx.header.ImageFormat {
	case 17:
		if !bitmapPayloadFits(raw, 9) {
			return nil
		}
	case 18:
		if !bitmapPayloadFits(raw, 12) {
			return nil
		}
	}
	image, err := parseBitmapDataMetrics(raw, 0, tables.Offset32(len(raw)), idx.header.ImageFormat)
	if err != nil {
		return nil
	}
	return &image
}

func (idx colorBitmapIndex) fixedImage(i int, size uint32, metrics tables.SmallGlyphMetrics) *bitmapImage {
	start := uint64(i) * uint64(size)
	raw := idx.record(start, start+uint64(size))
	if raw == nil || (idx.header.ImageFormat == 19 && !bitmapPayloadFits(raw, 4)) {
		return nil
	}
	image, err := parseBitmapDataStandalone(raw, 0, uint32(len(raw)), idx.header.ImageFormat)
	if err != nil {
		return nil
	}
	return &bitmapImage{image: image, metrics: metrics}
}

func bitmapPayloadFits(record []byte, headerSize int) bool {
	return len(record) >= headerSize &&
		binary.BigEndian.Uint32(record[headerSize-4:]) <= uint32(len(record)-headerSize)
}
