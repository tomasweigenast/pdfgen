package subset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"slices"
)

// Program returns data, a standalone sfnt such as another subsetter writes,
// as the font program of a PDF font: with only the tables that [Font.Subset]
// keeps, a cmap that maps chars to glyphs of data, and, for CID-keyed CFF outlines, CIDs that are the
// glyph indices, so that a CIDFontType0 font selects glyph i with code i.
// Variable fonts and CFF2 outlines must be instanced first: they are
// rejected. data is not modified.
func Program(data []byte, hinting bool, chars map[rune]uint16) ([]byte, error) {
	tables, version, err := readTables(data, 0)
	if err != nil {
		return nil, err
	}
	for _, tag := range []string{"CFF2", "fvar", "gvar"} {
		if _, ok := tables[tag]; ok {
			return nil, fmt.Errorf("%w: %s table", ErrUnsupported, tag)
		}
	}
	tags := []string{"head", "hhea", "hmtx", "maxp"}
	cff, isCFF := tables["CFF "]
	if isCFF {
		tags = append(tags, "CFF ")
	} else {
		tags = append(tags, "glyf", "loca")
	}
	out := make(map[string][]byte, len(tags)+4)
	for _, tag := range tags {
		table, ok := tables[tag]
		if !ok {
			return nil, fmt.Errorf("missing %q table", tag)
		}
		out[tag] = table
	}
	if hinting && !isCFF {
		for _, tag := range []string{"cvt ", "fpgm", "prep"} {
			if table, ok := tables[tag]; ok {
				out[tag] = table
			}
		}
	}
	// See Font.Subset for why the cmap stays: Ghostscript also draws
	// unhinted TrueType glyphs differently when it maps nothing.
	out["cmap"] = characterMap(chars)
	if isCFF && isCIDKeyed(cff) {
		n, err := GlyphCount(data, 0)
		if err != nil {
			return nil, err
		}
		if out["CFF "], err = renumberCIDs(cff, n); err != nil {
			return nil, fmt.Errorf("CFF: %w", err)
		}
	}
	return writeSFNT(version, out), nil
}

// renumberCIDs returns a copy of a CID-keyed CFF table of n glyphs whose
// charset gives each glyph its index as CID.
func renumberCIDs(table []byte, n int) ([]byte, error) {
	var l cffLayout
	if err := parseCFFHeader(table, &l); err != nil {
		return nil, err
	}
	charset := -1
	for _, e := range l.top {
		if e.op == cffOpCharset && len(e.values) == 1 {
			charset = e.values[0]
		}
	}
	if charset <= 2 {
		return nil, errors.New("CID-keyed CFF without a charset")
	}
	out := bytes.Clone(table)
	if err := renumberCharset(out, charset, n); err != nil {
		return nil, err
	}
	return out, nil
}

// renumberCharset rewrites in place the charset at off of a table of n
// glyphs so that glyph i has CID i. It keeps the format, which always fits:
// format 0 has an entry for each glyph, and the ranges of formats 1 and 2
// that cover n-1 CIDs are at least as many as the ranges of consecutive
// CIDs, each as long as the format allows, that do.
func renumberCharset(table []byte, off, n int) error {
	raw, err := cffCharset(table, off, n)
	if err != nil {
		return err
	}
	switch raw[0] {
	case 0:
		for i := 1; i < n; i++ {
			binary.BigEndian.PutUint16(raw[2*i-1:], uint16(i))
		}
	default:
		size, most := 3, 0xFF
		if raw[0] == 2 {
			size, most = 4, 0xFFFF
		}
		at := 1
		for first := 1; first < n; first += most + 1 {
			left := min(n-1-first, most)
			if at+size > len(raw) {
				return errors.New("bad charset")
			}
			binary.BigEndian.PutUint16(raw[at:], uint16(first))
			if size == 3 {
				raw[at+2] = byte(left)
			} else {
				binary.BigEndian.PutUint16(raw[at+2:], uint16(left))
			}
			at += size
		}
	}
	return nil
}

// Advances returns the advance width of each glyph of the face at index, in
// font units, from its hmtx table.
func Advances(data []byte, index int) ([]uint16, error) {
	tables, _, err := readTables(data, index)
	if err != nil {
		return nil, err
	}
	n, err := GlyphCount(data, index)
	if err != nil {
		return nil, err
	}
	hhea, hmtx := tables["hhea"], tables["hmtx"]
	if len(hhea) < 36 {
		return nil, errors.New("missing hhea table")
	}
	metrics := int(binary.BigEndian.Uint16(hhea[34:]))
	if metrics == 0 || metrics > n || 4*metrics > len(hmtx) {
		return nil, errors.New("bad horizontal metrics")
	}
	adv := make([]uint16, n)
	for i := range adv {
		adv[i] = binary.BigEndian.Uint16(hmtx[4*min(i, metrics-1):])
	}
	return adv, nil
}

// characterMap returns a cmap table with one Windows Unicode BMP subtable of
// format 4 that maps the BMP characters of chars. A PDF does not find glyphs
// with it, so characters that do not fit are left out: those beyond the BMP
// and, past the size limit of the subtable, the last ones.
func characterMap(chars map[rune]uint16) []byte {
	codes := make([]rune, 0, len(chars))
	for r, gid := range chars {
		if r >= 0 && r < 0xFFFF && gid != 0 {
			codes = append(codes, r)
		}
	}
	slices.Sort(codes)
	type segment struct{ start, end, delta uint16 }
	// The subtable is 16 bytes and 8 per segment, the final one included.
	const most = (0xFFFF-16)/8 - 1
	var segs []segment
	for _, r := range codes {
		delta := uint16(chars[r]) - uint16(r)
		if n := len(segs); n > 0 && segs[n-1].end+1 == uint16(r) && segs[n-1].delta == delta {
			segs[n-1].end++
			continue
		}
		if len(segs) == most {
			break
		}
		segs = append(segs, segment{uint16(r), uint16(r), delta})
	}
	segs = append(segs, segment{0xFFFF, 0xFFFF, 1})

	n := len(segs)
	selector := bits.Len(uint(n)) - 1
	searchRange := 2 << selector
	length := 16 + 8*n
	out := make([]byte, 12+length)
	binary.BigEndian.PutUint16(out[2:], 1) // one subtable
	binary.BigEndian.PutUint16(out[4:], 3) // Windows
	binary.BigEndian.PutUint16(out[6:], 1) // Unicode BMP
	binary.BigEndian.PutUint32(out[8:], 12)
	sub := out[12:]
	binary.BigEndian.PutUint16(sub[0:], 4)
	binary.BigEndian.PutUint16(sub[2:], uint16(length))
	binary.BigEndian.PutUint16(sub[6:], uint16(2*n))
	binary.BigEndian.PutUint16(sub[8:], uint16(searchRange))
	binary.BigEndian.PutUint16(sub[10:], uint16(selector))
	binary.BigEndian.PutUint16(sub[12:], uint16(2*n-searchRange))
	for i, seg := range segs {
		binary.BigEndian.PutUint16(sub[14+2*i:], seg.end)
		binary.BigEndian.PutUint16(sub[16+2*n+2*i:], seg.start)
		binary.BigEndian.PutUint16(sub[16+4*n+2*i:], seg.delta)
		// idRangeOffset stays zero.
	}
	return out
}
