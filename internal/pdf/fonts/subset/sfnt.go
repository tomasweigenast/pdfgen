package subset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"sort"
	"strings"

	tdfont "github.com/tdewolff/font"
)

// ErrUnsupported is wrapped by the errors for fonts that cannot be subset
// yet. Callers fall back to embedding the whole font.
var ErrUnsupported = errors.New("unsupported font")

// Options select what the subset keeps.
type Options struct {
	// KeepNotdef keeps the outline of glyph 0. Without it glyph 0 is empty,
	// which is what a document wants unless it displays missing glyphs.
	KeepNotdef bool
	// Hinting keeps the hints: the hinting programs (cvt, fpgm, prep) and
	// glyph instructions of TrueType fonts, and the stem hints and masks of
	// CFF charstrings.
	Hinting bool
	// KeepCharStrings keeps the CFF charstrings as the subsetter writes
	// them, with their subroutines and hints, instead of flattening them.
	// It is for the fonts whose charstrings cannot be flattened.
	KeepCharStrings bool
	// Blank empties every outline, .notdef included. It is for fonts whose
	// glyphs are drawn from images: the text stays in the document for
	// selection and search, but shows nothing.
	Blank bool
}

// Font is a parsed font. Subsetting does not change it, so a Font can be
// subset several times.
type Font struct {
	sfnt *tdfont.SFNT
	// cid is the CFF table of a CID-keyed font, which is subset apart from
	// the other tables.
	cid *cidCFF
	// inst instances the glyphs of each subset, for variable fonts and
	// CFF2 outlines.
	inst *variable
}

// Parse reads the face at index of an sfnt or collection. WOFF data must be
// decompressed by the caller. A variable font is read without its
// variations: its subsets have the outlines of the default instance. CFF2
// outlines are converted to CFF at the default instance.
func Parse(data []byte, index int) (*Font, error) {
	return parse(data, index, nil, true)
}

// ParseInstance is [Parse] for the instance of a variable font at coords,
// which give the value of some axes in design units; the other axes stay at
// their default. Subsets have the outlines and advances of the instance and
// none of the variation tables. Errors on variation data wrap
// [ErrVariations].
func ParseInstance(data []byte, index int, coords []Coord) (*Font, error) {
	return parse(data, index, coords, false)
}

func parse(data []byte, index int, coords []Coord, static bool) (*Font, error) {
	tables, version, err := readTables(data, index)
	if err != nil {
		return nil, err
	}
	v, err := newVariable(tables, coords, static)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return parseTables(tables, version)
	}
	// Instancing .notdef alone checks the instance and gives the font its
	// glyph count and outline format; each subset instances its glyphs.
	st, version, err := v.instance([]uint16{0}, false)
	if err != nil {
		return nil, err
	}
	f, err := parseTables(st, version)
	if err != nil {
		return nil, err
	}
	f.inst = v
	return f, nil
}

func parseTables(tables map[string][]byte, version uint32) (*Font, error) {
	if _, ok := tables["CFF2"]; ok {
		return nil, fmt.Errorf("%w: CFF2 outlines", ErrUnsupported)
	}
	if err := addEmptyOutlines(tables); err != nil {
		return nil, err
	}
	var cid *cidCFF
	var err error
	if table, ok := tables["CFF "]; ok && isCIDKeyed(table) {
		if cid, err = parseCIDCFF(table); err != nil {
			return nil, fmt.Errorf("%w: CID-keyed CFF: %v", ErrUnsupported, err)
		}
		maxp := tables["maxp"]
		if len(maxp) < 6 || int(binary.BigEndian.Uint16(maxp[4:])) != len(cid.charStrings) {
			return nil, fmt.Errorf("%w: CID-keyed CFF: glyph count differs from maxp", ErrUnsupported)
		}
		// The other tables are subset by glyph index, whatever the
		// outlines; a placeholder keeps the parser to them.
		tables["CFF "] = placeholderCFF(len(cid.charStrings))
	}

	// The font parser cannot be stopped once it loops on a DICT.
	if table, ok := tables["CFF "]; ok {
		if err := checkCFFRealNumbers(table); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
		}
	}
	// A single face parses faster and without the collection directory.
	// Tables the subset does not embed are dropped or replaced when the
	// parser rejects them, so that only broken outlines or metrics make
	// the whole font embedded.
	sf, err := parseSanitized(version, tables)
	if err != nil {
		if _, cff := tables["CFF "]; cff {
			return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
		}
		return nil, fmt.Errorf("parsing font: %w", err)
	}
	if !sf.IsCFF && !sf.IsTrueType {
		return nil, fmt.Errorf("%w: no outlines", ErrUnsupported)
	}
	if sf.IsTrueType && sf.Glyf != nil {
		// Bounding the components of all the glyphs bounds those of any
		// subset, which is then safe to compute.
		all := make([]uint16, sf.NumGlyphs())
		for g := range all {
			all[g] = uint16(g)
		}
		if err := checkComposites(all, glyfData(sf)); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
		}
	}
	return &Font{sfnt: sf, cid: cid}, nil
}

// glyfData returns the function that gives the glyf data of a glyph of sf,
// nil for glyphs whose loca offsets fall outside the table: the font parser
// slices the table with them unchecked.
func glyfData(sf *tdfont.SFNT) func(uint16) []byte {
	return func(g uint16) (data []byte) {
		defer func() {
			if recover() != nil {
				data = nil
			}
		}()
		return sf.Glyf.Get(g)
	}
}

func parseSFNT(data []byte) (sf *tdfont.SFNT, err error) {
	defer func() {
		if value := recover(); value != nil {
			sf = nil
			err = fmt.Errorf("font parser panic: %v", value)
		}
	}()
	return tdfont.ParseSFNT(data, 0)
}

// subsetSFNT runs the subsetter, which may panic on malformed data that
// parsing did not reject.
func subsetSFNT(sf *tdfont.SFNT, glyphs []uint16, tags []string) (sub *tdfont.SFNT, err error) {
	defer func() {
		if value := recover(); value != nil {
			sub = nil
			err = fmt.Errorf("font subsetter panic: %v", value)
		}
	}()
	return sf.Subset(glyphs, tdfont.SubsetOptions{Tables: tags})
}

// withoutCmap returns the parsed font with an empty cmap in place of its own.
func (f *Font) withoutCmap() (*tdfont.SFNT, error) {
	tables := make(map[string][]byte, len(f.sfnt.Tables))
	for tag, table := range f.sfnt.Tables {
		tables[tag] = table
	}
	tables["cmap"] = emptyCmap
	version := uint32(0x00010000)
	if f.sfnt.IsCFF {
		version = tagOTTO
	}
	return parseSFNT(writeSFNT(version, tables))
}

// IsCFF reports whether the outlines are PostScript (CFF) outlines.
func (f *Font) IsCFF() bool { return f.sfnt.IsCFF }

// NumGlyphs returns the number of glyphs of the font.
func (f *Font) NumGlyphs() int { return int(f.sfnt.NumGlyphs()) }

// Full returns the face at index as a standalone sfnt with all its glyphs.
// Data that already is a standalone sfnt is returned unchanged.
func Full(data []byte, index int) ([]byte, error) {
	if len(data) >= 4 && string(data[:4]) != "ttcf" {
		return data, nil
	}
	tables, version, err := readTables(data, index)
	if err != nil {
		return nil, err
	}
	return writeSFNT(version, tables), nil
}

// FullInstance is [Full] for the instance of a variable font at coords (see
// [ParseInstance]), or for a font with CFF2 outlines, converted to CFF.
// Errors on variation data wrap [ErrVariations].
func FullInstance(data []byte, index int, coords []Coord) ([]byte, error) {
	tables, _, err := readTables(data, index)
	if err != nil {
		return nil, err
	}
	v, err := newVariable(tables, coords, false)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return Full(data, index)
	}
	st, version, err := v.instance(nil, true)
	if err != nil {
		return nil, err
	}
	return writeSFNT(version, st), nil
}

// FullBlank returns the face at index as a standalone sfnt with all its
// glyphs empty and without the tables that hold color glyph data.
func FullBlank(data []byte, index int) ([]byte, error) {
	tables, version, err := readTables(data, index)
	if err != nil {
		return nil, err
	}
	for _, tag := range []string{"CBDT", "CBLC", "SVG ", "COLR", "CPAL", "sbix"} {
		delete(tables, tag)
	}
	if err := blankOutlines(tables); err != nil {
		return nil, fmt.Errorf("blanking outlines: %w", err)
	}
	return writeSFNT(version, tables), nil
}

// Subset returns an sfnt that contains only glyphs. Glyph i of the result is
// glyphs[i] of the font, and glyphs[0] must be 0 (.notdef). Glyph 0 may be
// repeated, which gives several .notdef glyphs; any other glyph may appear
// once. TrueType composite glyphs pull in the glyphs they use, which are
// appended after the requested ones.
func (f *Font) Subset(glyphs []uint16, opts Options) ([]byte, error) {
	if len(glyphs) == 0 || glyphs[0] != 0 {
		return nil, errors.New("subset: the first glyph must be .notdef")
	}
	seen := make(map[uint16]bool, len(glyphs))
	for _, g := range glyphs {
		if int(g) >= f.NumGlyphs() {
			return nil, fmt.Errorf("subset: glyph %d out of range (%d glyphs)", g, f.NumGlyphs())
		}
		if g != 0 && seen[g] {
			return nil, fmt.Errorf("subset: glyph %d listed twice", g)
		}
		seen[g] = true
	}
	if f.inst != nil {
		tables, version, err := f.inst.instance(glyphs, false)
		if err != nil {
			return nil, fmt.Errorf("instancing font: %w", err)
		}
		static, err := parseTables(tables, version)
		if err != nil {
			return nil, fmt.Errorf("instancing font: %w", err)
		}
		return static.Subset(glyphs, opts)
	}

	// Flattening the charstrings first bounds the work done on the
	// subroutines of a hostile font before the subsetter walks them.
	var cidTable []byte
	if f.cid != nil {
		var err error
		if cidTable, err = f.cid.subset(glyphs, opts); err != nil {
			return nil, fmt.Errorf("subsetting font: %w", err)
		}
	}
	var charStrings [][]byte
	flatten := f.sfnt.IsCFF && f.cid == nil && !opts.KeepCharStrings
	if flatten && !opts.Blank {
		var err error
		if charStrings, err = flattenCFF(f.sfnt.Tables["CFF "], glyphs, opts.Hinting); err != nil {
			return nil, fmt.Errorf("subsetting font: %w", err)
		}
	}

	// The cmap is not required by CIDFontType2 with an identity CIDToGIDMap
	// (ISO 32000-1 section 9.7.4.2), but Ghostscript draws such programs
	// differently when it is missing.
	tags := []string{"cmap", "head", "hhea", "hmtx", "maxp"}
	if f.sfnt.IsCFF {
		tags = append(tags, "CFF ")
	} else {
		tags = append(tags, "glyf", "loca")
		if opts.Hinting {
			for _, t := range []string{"cvt ", "fpgm", "prep"} {
				if _, ok := f.sfnt.Tables[t]; ok {
					tags = append(tags, t)
				}
			}
		}
	}
	if f.sfnt.IsTrueType && f.sfnt.Glyf != nil {
		if err := checkComposites(glyphs, glyfData(f.sfnt)); err != nil {
			return nil, fmt.Errorf("subsetting font: %w", err)
		}
	}
	// Subset gives up on glyphs it cannot find, and modifies the slice it is
	// given.
	src := f.sfnt
	if reduced, tooLarge := reduceCmap(f.sfnt, glyphs); reduced != nil {
		src = reduced
	} else if tooLarge {
		// The subsetter would read the whole cmap, which names too many
		// characters: the subset does without it, like below.
		if plain, err := f.withoutCmap(); err == nil {
			src = plain
		}
	}
	sub, err := subsetSFNT(src, append([]uint16(nil), glyphs...), tags)
	if err != nil && strings.Contains(err.Error(), "cmap:") {
		// The subsetter writes a new cmap for the glyphs it keeps, and
		// the table it writes for some fonts (for example, a segment that
		// maps codes to glyphs with a zero delta) does not read back. The
		// PDF does not use the cmap to find glyphs, so the glyphs are
		// subset from the font with an empty one.
		if plain, perr := f.withoutCmap(); perr == nil {
			sub, err = subsetSFNT(plain, append([]uint16(nil), glyphs...), tags)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("subsetting font: %w", err)
	}

	tables := sub.Tables
	if opts.Blank {
		if err := blankOutlines(tables); err != nil {
			return nil, fmt.Errorf("blanking outlines: %w", err)
		}
	} else if opts.KeepNotdef && f.cid == nil {
		if err := f.restoreNotdef(tables, glyphs); err != nil {
			return nil, fmt.Errorf("restoring .notdef: %w", err)
		}
	}
	if flatten {
		if err := rewriteCFFSubset(tables, charStrings, glyphs, opts.Hinting); err != nil {
			return nil, fmt.Errorf("rewriting charstrings: %w", err)
		}
	}
	if sub.IsTrueType && !opts.Blank {
		if err := f.rewriteOutlines(tables, glyphs, opts); err != nil {
			return nil, fmt.Errorf("rewriting outlines: %w", err)
		}
	}
	if cidTable != nil {
		tables["CFF "] = cidTable
	}
	if sub.IsTrueType && !opts.Hinting {
		tables["maxp"] = unhintedMaxp(tables["maxp"])
	}
	version := uint32(0x00010000)
	if sub.IsCFF {
		version = tagOTTO
	}
	return writeSFNT(version, tables), nil
}

const tagOTTO = 0x4F54544F

// emptyCmap is a cmap table that maps no character: one Windows Unicode BMP
// subtable of format 4 with only the final segment.
var emptyCmap = []byte{
	0, 0, 0, 1, // version, one subtable
	0, 3, 0, 1, 0, 0, 0, 12, // platform 3, encoding 1, offset
	0, 4, 0, 24, 0, 0, // format 4, length, language
	0, 2, 0, 2, 0, 0, 0, 0, // segCountX2, searchRange, entrySelector, rangeShift
	0xFF, 0xFF, 0, 0, // endCode, reservedPad
	0xFF, 0xFF, 0, 1, 0, 0, // startCode, idDelta, idRangeOffset
}

// readTables returns the tables of the face at index and its sfnt version.
func readTables(b []byte, index int) (map[string][]byte, uint32, error) {
	if len(b) < 12 {
		return nil, 0, errors.New("font data too short")
	}
	dir := 0
	if string(b[:4]) == "ttcf" {
		n := binary.BigEndian.Uint32(b[8:])
		if index < 0 || uint64(index) >= uint64(n) || uint64(n) > uint64((len(b)-12)/4) {
			return nil, 0, fmt.Errorf("font index %d out of range", index)
		}
		offset := binary.BigEndian.Uint32(b[12+4*index:])
		if uint64(offset) > uint64(len(b)-12) {
			return nil, 0, errors.New("truncated font directory")
		}
		dir = int(offset)
	} else if index != 0 {
		return nil, 0, fmt.Errorf("font index %d out of range", index)
	}
	version := binary.BigEndian.Uint32(b[dir:])
	n := int(binary.BigEndian.Uint16(b[dir+4:]))
	if n > (len(b)-dir-12)/16 {
		return nil, 0, errors.New("truncated font directory")
	}
	tables := make(map[string][]byte, n)
	for i := 0; i < n; i++ {
		rec := b[dir+12+16*i:]
		offset := binary.BigEndian.Uint32(rec[8:])
		length := binary.BigEndian.Uint32(rec[12:])
		if uint64(offset)+uint64(length) > uint64(len(b)) {
			return nil, 0, fmt.Errorf("table %q outside the font data", rec[:4])
		}
		start, end := int(offset), int(offset)+int(length)
		tables[string(rec[:4])] = b[start:end:end]
	}
	return tables, version, nil
}

// writeSFNT serializes tables in tag order. The head table is written as it
// is, apart from checkSumAdjustment: its created and modified dates come from
// the source font, which keeps the output reproducible.
func writeSFNT(version uint32, tables map[string][]byte) []byte {
	tags := make([]string, 0, len(tables))
	for t := range tables {
		tags = append(tags, t)
	}
	sort.Strings(tags)

	n := len(tags)
	entrySelector, searchRange := 0, 0
	if n > 0 {
		entrySelector = bits.Len(uint(n)) - 1
		searchRange = 16 << entrySelector
	}

	size := 12 + 16*n
	for _, t := range tags {
		size += (len(tables[t]) + 3) &^ 3
	}
	out := make([]byte, 12+16*n, size)
	binary.BigEndian.PutUint32(out, version)
	binary.BigEndian.PutUint16(out[4:], uint16(n))
	binary.BigEndian.PutUint16(out[6:], uint16(searchRange))
	binary.BigEndian.PutUint16(out[8:], uint16(entrySelector))
	binary.BigEndian.PutUint16(out[10:], uint16(16*n-searchRange))

	adjustment := -1
	for i, t := range tags {
		data := tables[t]
		off := len(out)
		if t == "head" && len(data) >= 12 {
			data = bytes.Clone(data)
			binary.BigEndian.PutUint32(data[8:], 0)
			adjustment = off + 8
		}
		rec := out[12+16*i:]
		copy(rec, t)
		binary.BigEndian.PutUint32(rec[4:], checksum(data))
		binary.BigEndian.PutUint32(rec[8:], uint32(off))
		binary.BigEndian.PutUint32(rec[12:], uint32(len(data)))
		out = append(out, data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	if adjustment >= 0 {
		binary.BigEndian.PutUint32(out[adjustment:], 0xB1B0AFBA-checksum(out))
	}
	return out
}

func checksum(b []byte) uint32 {
	var sum uint32
	for ; len(b) >= 4; b = b[4:] {
		sum += binary.BigEndian.Uint32(b)
	}
	if len(b) > 0 {
		var last [4]byte
		copy(last[:], b)
		sum += binary.BigEndian.Uint32(last[:])
	}
	return sum
}

// GlyphCount returns the number of glyphs of the face at index, from its maxp
// table. It works for any font, including those Parse does not support.
func GlyphCount(data []byte, index int) (int, error) {
	tables, _, err := readTables(data, index)
	if err != nil {
		return 0, err
	}
	maxp := tables["maxp"]
	if len(maxp) < 6 {
		return 0, errors.New("missing maxp table")
	}
	return int(binary.BigEndian.Uint16(maxp[4:])), nil
}

// rewriteOutlines applies the TrueType-only options to the glyphs of a
// subset: it restores the outline of .notdef and drops hinting programs.
func (f *Font) rewriteOutlines(tables map[string][]byte, glyphs []uint16, opts Options) error {
	if !opts.KeepNotdef && opts.Hinting {
		return nil
	}
	var notdef []byte
	if opts.KeepNotdef && f.sfnt.Glyf != nil {
		// A composite .notdef would need its components.
		if data := glyfData(f.sfnt)(0); len(data) == 0 || data[0]&0x80 == 0 {
			notdef = data
		}
	}
	return rewriteGlyf(tables, func(i int, g []byte) []byte {
		if i < len(glyphs) && glyphs[i] == 0 && notdef != nil {
			g = notdef
		}
		if !opts.Hinting {
			g = stripInstructions(g)
		}
		return g
	})
}

// addEmptyOutlines gives empty glyf and loca tables to a font that has
// neither TrueType nor CFF outlines, such as a font of bitmap glyphs only:
// its glyphs are then subset like empty TrueType glyphs. A maxp table of
// version 0.5, which such fonts may have, is extended to version 1.0 with
// zero limits.
func addEmptyOutlines(tables map[string][]byte) error {
	_, glyf := tables["glyf"]
	_, cff := tables["CFF "]
	if glyf || cff {
		return nil
	}
	head, maxp := tables["head"], tables["maxp"]
	if len(head) < 54 || len(maxp) < 6 {
		return fmt.Errorf("%w: no outlines", ErrUnsupported)
	}
	entry := 2
	if binary.BigEndian.Uint16(head[50:]) != 0 {
		entry = 4
	}
	if binary.BigEndian.Uint32(maxp) == 0x00005000 {
		long := make([]byte, 32)
		binary.BigEndian.PutUint32(long, 0x00010000)
		copy(long[4:6], maxp[4:6])
		tables["maxp"] = long
	}
	tables["glyf"] = []byte{}
	tables["loca"] = make([]byte, (int(binary.BigEndian.Uint16(maxp[4:]))+1)*entry)
	return nil
}
