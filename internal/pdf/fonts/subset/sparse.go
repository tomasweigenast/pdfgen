package subset

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"

	tdfont "github.com/tdewolff/font"
)

// These limits bound the copies and scans made by the selective path. Fonts
// outside them are left to the regular parser.
const (
	maxSparseMetadata = 4 << 20
	maxSparseOutlines = 64 << 20
	maxSparseTables   = 256
	maxSparseDepth    = 8
)

// SparseFont holds the parsed metadata and ranges of an uncompressed,
// static TrueType face. The input bytes must stay immutable.
type SparseFont struct {
	metadata *tdfont.SFNT
	version  uint32
	glyf     []byte
	offsets  []uint32
}

// OpenSparse checks whether the selective subsetter can handle this face
// before its glyphs are assigned CIDs. A nil result leaves the decision to
// the regular parser, including for malformed fonts it accepts.
func OpenSparse(data []byte, index int) *SparseFont {
	tables, version, err := readTables(data, index)
	if err != nil || len(tables) > maxSparseTables {
		return nil
	}
	if version != 0x00010000 && version != 0x74727565 { // "true"
		return nil
	}
	for _, tag := range []string{"CFF ", "CFF2", "fvar", "gvar"} {
		if _, ok := tables[tag]; ok {
			return nil
		}
	}
	var lastTag string
	var size uint64
	for tag, table := range tables {
		lastTag = max(lastTag, tag)
		size += (uint64(len(table)) + 3) &^ 3
	}
	// The regular parser checks the offsets of a reserialized directory.
	if len(tables[lastTag]) == 0 || size+uint64(12+16*len(tables)) > 1<<32-1 {
		return nil
	}

	glyf, ok := tables["glyf"]
	if !ok || len(glyf) > maxSparseOutlines {
		return nil
	}
	offsets := sparseOffsets(tables)
	if offsets == nil {
		return nil
	}
	f := &SparseFont{version: version, glyf: glyf, offsets: offsets}

	// Keep every table the parser reads or the subsetter emits. The other
	// directory entries have been checked by readTables.
	small := map[string][]byte{"glyf": {}}
	var metadataSize int
	for _, tag := range []string{
		"head", "hhea", "hmtx", "maxp", "cmap", "name", "post", "OS/2",
		"vhea", "vmtx", "cvt ", "fpgm", "prep",
	} {
		if b, ok := tables[tag]; ok {
			if len(b) > maxSparseMetadata-metadataSize {
				return nil
			}
			metadataSize += len(b)
			small[tag] = b
		}
	}
	small["loca"] = make([]byte, len(tables["loca"]))
	f.metadata, err = parseSanitized(version, small)
	if err != nil {
		return nil
	}
	if f.metadata.OS2 != nil && f.metadata.OS2.Version <= 1 && !f.canEstimateHeights() {
		return nil
	}
	return f
}

// canEstimateHeights preserves the full parser's outline checks when it
// estimates the heights absent from early OS/2 tables.
func (f *SparseFont) canEstimateHeights() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	gids := []uint16{f.metadata.GlyphIndex('x'), f.metadata.GlyphIndex('H')}
	for _, g := range gids {
		if int(g) >= len(f.offsets)-1 {
			return false
		}
		if data := f.glyph(g); len(data) > 0 && data[0]&0x80 != 0 {
			return false
		}
	}
	sf, err := f.withOutlines(gids)
	if err != nil {
		return false
	}
	for _, g := range gids {
		// Contour errors are ignored by the full parser.
		_, _ = sf.Glyf.Contour(g)
	}
	return true
}

func sparseOffsets(tables map[string][]byte) []uint32 {
	head, maxp, loca := tables["head"], tables["maxp"], tables["loca"]
	if len(head) < 54 || len(maxp) < 6 {
		return nil
	}
	n := int(binary.BigEndian.Uint16(maxp[4:])) + 1
	format := binary.BigEndian.Uint16(head[50:])
	if format > 1 || len(loca) != (2+2*int(format))*n {
		return nil
	}
	offsets := make([]uint32, n)
	var prev uint32
	limit := uint32(len(tables["glyf"]))
	for i := range offsets {
		var off uint32
		if format == 0 {
			off = 2 * uint32(binary.BigEndian.Uint16(loca[i*2:]))
		} else {
			off = binary.BigEndian.Uint32(loca[i*4:])
		}
		if off < prev || off > limit {
			return nil
		}
		offsets[i] = off
		prev = off
	}
	return offsets
}

func (f *SparseFont) glyph(g uint16) []byte {
	i := int(g)
	return f.glyf[f.offsets[i]:f.offsets[i+1]]
}

// visitComponents reads only the component records, skipping instructions and
// coordinate data. This uses the same flag precedence as the subsetter.
func visitComponents(data []byte, visit func(uint16) bool) bool {
	if len(data) == 0 {
		return true
	}
	if len(data) < 10 {
		return false
	}
	if data[0]&0x80 == 0 {
		return true
	}
	for b := data[10:]; len(b) >= 6; {
		flags := binary.BigEndian.Uint16(b)
		size := 6
		if flags&compArgWords != 0 {
			size += 2
		}
		switch {
		case flags&compScale != 0:
			size += 2
		case flags&compXYScale != 0:
			size += 4
		case flags&compTwoByTwo != 0:
			size += 8
		}
		if len(b) < size || !visit(binary.BigEndian.Uint16(b[2:])) {
			return false
		}
		if flags&compMore == 0 {
			return true
		}
		b = b[size:]
	}
	return false
}

// validComposites checks the composites reachable from glyphs, so reading no
// more of the glyf table than the subset needs. A cycle, an out-of-range
// component or excessive expansion among them is reported, while one in an
// unused glyph does not matter. Memoized expansion counts include repeated
// references, just as in checkComposites.
func (f *SparseFont) validComposites(glyphs []uint16) bool {
	const visiting = -1
	counts := make([]int32, len(f.offsets)-1)
	heights := make([]uint8, len(counts))
	var expand func(uint16, int) int32
	expand = func(g uint16, depth int) int32 {
		if int(g) >= len(counts) || depth > maxSparseDepth {
			return visiting
		}
		if n := counts[g]; n != 0 {
			return n
		}
		counts[g] = visiting
		var size int32 = 1
		if !visitComponents(f.glyph(g), func(child uint16) bool {
			n := expand(child, depth+1)
			if n < 0 {
				return false
			}
			heights[g] = max(heights[g], heights[child]+1)
			size += n
			return size <= maxCompositeComponents && heights[g] <= maxSparseDepth
		}) {
			return visiting
		}
		counts[g] = size
		return size
	}
	var total int32
	for _, g := range glyphs {
		n := expand(g, 0)
		if n < 0 {
			return false
		}
		if g != 0 {
			total += n
			if total > maxCompositeComponents {
				return false
			}
		}
	}
	return true
}

// Subset materializes the requested outlines and their transitive
// dependencies, then uses the same subsetter and writer as a regular font.
func (f *SparseFont) Subset(glyphs []uint16, opts Options) ([]byte, error) {
	if !f.validComposites(glyphs) {
		return nil, errors.New("invalid composite glyphs")
	}
	sf, err := f.withOutlines(glyphs)
	if err != nil {
		return nil, err
	}
	return (&Font{sfnt: sf}).Subset(glyphs, opts)
}

func (f *SparseFont) withOutlines(glyphs []uint16) (*tdfont.SFNT, error) {
	keep := make([]bool, len(f.offsets)-1)
	var size int
	var mark func(uint16) bool
	mark = func(g uint16) bool {
		if int(g) >= len(keep) {
			return false
		}
		if keep[g] {
			return true
		}
		keep[g] = true
		data := f.glyph(g)
		size += len(data)
		return visitComponents(data, mark)
	}
	for _, g := range glyphs {
		if !mark(g) {
			return nil, fmt.Errorf("collecting glyph %d and its components", g)
		}
	}

	head := append([]byte(nil), f.metadata.Tables["head"]...)
	binary.BigEndian.PutUint16(head[50:], 1)
	glyf := make([]byte, 0, size)
	loca := make([]byte, 4*len(f.offsets))
	for g, used := range keep {
		if used {
			glyf = append(glyf, f.glyph(uint16(g))...)
		}
		binary.BigEndian.PutUint32(loca[4*(g+1):], uint32(len(glyf)))
	}

	// Parse just the replacement outline tables and attach them to a copy
	// of the metadata. The subsetter chooses its own loca format on output.
	meta := f.metadata.Tables
	outlines := map[string][]byte{
		"head": head, "loca": loca, "glyf": glyf,
		"maxp": meta["maxp"], "hhea": meta["hhea"], "hmtx": meta["hmtx"],
	}
	parsed, err := tdfont.ParseEmbeddedSFNT(writeSFNT(f.version, outlines), 0)
	if err != nil {
		return nil, fmt.Errorf("parsing selective outlines: %w", err)
	}
	if parsed.Glyf == nil {
		return nil, errors.New("missing selective outlines")
	}
	sf := *f.metadata
	sf.Glyf, sf.Loca = parsed.Glyf, parsed.Loca
	// withoutCmap can reparse the input if the subset's cmap is rejected.
	sf.Tables = maps.Clone(meta)
	sf.Tables["head"], sf.Tables["glyf"], sf.Tables["loca"] = head, glyf, loca
	return &sf, nil
}
