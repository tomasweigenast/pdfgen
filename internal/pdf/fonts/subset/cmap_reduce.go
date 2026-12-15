package subset

import (
	"encoding/binary"
	"errors"
	"reflect"
	"slices"

	tdfont "github.com/tdewolff/font"
)

// The subsetter writes the cmap of a subset from the characters of its
// glyphs, which it finds by inverting each subtable of the font's cmap
// into a map of every glyph to its characters. For a large font that map
// takes tens of megabytes, while a subset has a few dozen glyphs.
//
// withReducedCmap gives the subsetter a copy of the font whose cmap holds
// only the characters of the glyphs of the subset, each mapped to every
// glyph of the subset that a subtable maps it to, so that inverting it
// gives the subsetter the same characters for each glyph, and the subset
// and its cmap stay the same.

// maxReducedGroups is the number of groups of one format 12 subtable of a
// reduced cmap, below the parser's limit on segments.
const maxReducedGroups = 16384

var errNoCarrier = errors.New("no font to carry a reduced cmap")

// withReducedCmap returns a shallow copy of sf with a cmap reduced to the
// characters of glyphs, or nil when sf is to be subset as it is. glyphs is
// the glyph list given to the subsetter.
func withReducedCmap(sf *tdfont.SFNT, glyphs []uint16) (out *tdfont.SFNT) {
	defer func() {
		// Reading the parsed subtables relies on their layout. Anything
		// unexpected leaves the font to the subsetter unchanged.
		if recover() != nil {
			out = nil
		}
	}()
	if sf == nil || sf.Cmap == nil || sf.Maxp == nil || len(glyphs) == 0 {
		return nil
	}
	numGlyphs := int(sf.Maxp.NumGlyphs)
	list, ok := subsetGlyphList(sf, glyphs)
	if !ok {
		return nil
	}
	var maxGlyph uint16
	for _, g := range list {
		if int(g) >= numGlyphs {
			return nil
		}
		maxGlyph = max(maxGlyph, g)
	}
	used := make([]bool, int(maxGlyph)+1)
	for _, g := range list {
		used[g] = true
	}

	// first[r] is the first glyph of the subset a subtable maps r to, and
	// more[r] the other ones, in the order the subtables give them.
	first := map[rune]uint16{}
	more := map[rune][]uint16{}
	add := func(r rune, id uint16) {
		if int(id) >= len(used) || !used[id] {
			return
		}
		if g, ok := first[r]; !ok {
			first[r] = id
		} else if g != id && !slices.Contains(more[r], id) {
			more[r] = append(more[r], id)
		}
	}
	subtables := reflect.ValueOf(sf.Cmap).Elem().FieldByName("Subtables")
	for i := 0; i < subtables.Len(); i++ {
		if !readSubtable(reflect.Indirect(subtables.Index(i).Elem()), add) {
			return nil
		}
	}

	cmap := reducedCmap(first, more)
	tiny, err := cmapCarrier(sf, cmap)
	if err != nil || tiny.Cmap == nil {
		return nil
	}
	cp := *sf
	cp.Cmap = tiny.Cmap
	return &cp
}

// subsetGlyphList returns the glyphs the subsetter asks the cmap about:
// glyphs, then for TrueType outlines the components they use, in the order
// the subsetter appends them.
func subsetGlyphList(sf *tdfont.SFNT, glyphs []uint16) ([]uint16, bool) {
	list := slices.Clone(glyphs)
	if !sf.IsTrueType {
		return list, true
	}
	if sf.Glyf == nil {
		return nil, false
	}
	seen := make(map[uint16]bool, len(list))
	for _, g := range list {
		seen[g] = true
	}
	for i, n := 0, len(list); i < n; i++ {
		if list[i] == 0 {
			continue
		}
		deps, err := sf.Glyf.Dependencies(list[i])
		if err != nil {
			return nil, false
		}
		for _, g := range deps[1:] {
			if !seen[g] {
				seen[g] = true
				list = append(list, g)
			}
		}
	}
	return list, true
}

// readSubtable calls add for each character and glyph of a parsed cmap
// subtable, as its inverted map pairs them. It reports false for a
// subtable it does not know, or one whose inversion would fail.
func readSubtable(v reflect.Value, add func(rune, uint16)) bool {
	if v.Kind() != reflect.Struct {
		return false
	}
	switch v.Type().Name() {
	case "cmapFormat0":
		ids := v.FieldByName("GlyphIdArray")
		for r := 0; r < ids.Len(); r++ {
			add(rune(r), uint16(ids.Index(r).Uint()))
		}
	case "cmapFormat4":
		start, end := v.FieldByName("StartCode"), v.FieldByName("EndCode")
		delta, offset := v.FieldByName("IdDelta"), v.FieldByName("IdRangeOffset")
		ids := v.FieldByName("GlyphIdArray")
		n := start.Len()
		if end.Len() != n || delta.Len() != n || offset.Len() != n {
			return false
		}
		for i := 0; i < n; i++ {
			first, lastCode := uint16(start.Index(i).Uint()), uint16(end.Index(i).Uint())
			d, o := int16(delta.Index(i).Int()), uint16(offset.Index(i).Uint())
			for r := rune(first); r <= rune(lastCode); r++ {
				var id uint16
				if o == 0 {
					id = uint16(d) + uint16(r)
				} else {
					j := int(o/2) + int(uint16(r)-first) - (n - i)
					if j < 0 || j >= ids.Len() {
						return false
					}
					id = uint16(ids.Index(j).Uint())
				}
				add(r, id)
			}
		}
	case "cmapFormat6":
		first := rune(v.FieldByName("FirstCode").Uint())
		ids := v.FieldByName("GlyphIdArray")
		for i := 0; i < ids.Len(); i++ {
			add(first+rune(i), uint16(ids.Index(i).Uint()))
		}
	case "cmapFormat12":
		start, end := v.FieldByName("StartCharCode"), v.FieldByName("EndCharCode")
		firstID := v.FieldByName("StartGlyphID")
		if end.Len() != start.Len() || firstID.Len() != start.Len() {
			return false
		}
		for i := 0; i < start.Len(); i++ {
			s, e, g := uint32(start.Index(i).Uint()), uint32(end.Index(i).Uint()), uint32(firstID.Index(i).Uint())
			if e < s || e > 0x10FFFF {
				return false
			}
			for r := s; r <= e; r++ {
				add(rune(r), uint16(r-s+g))
			}
		}
	case "cmapFormat14":
		m := v.FieldByName("glyphIDMap")
		if m.Kind() != reflect.Map {
			return false
		}
		for it := m.MapRange(); it.Next(); {
			add(rune(it.Key().Int()), uint16(it.Value().Uint()))
		}
	default:
		return false
	}
	return true
}

// reducedCmap returns a cmap table that maps each character of first to
// its glyph, and to the glyphs of more, in format 12 subtables: a
// character is in as many subtables as it has glyphs.
func reducedCmap(first map[rune]uint16, more map[rune][]uint16) []byte {
	runes := make([]rune, 0, len(first))
	for r := range first {
		runes = append(runes, r)
	}
	slices.Sort(runes)
	type group struct{ start, end, glyph uint32 }
	var subtables [][]group
	for layer := 0; ; layer++ {
		var groups []group
		for _, r := range runes {
			var g uint16
			switch {
			case layer == 0:
				g = first[r]
			case layer <= len(more[r]):
				g = more[r][layer-1]
			default:
				continue
			}
			if n := len(groups); n > 0 {
				last := &groups[n-1]
				if uint32(r) == last.end+1 && uint32(g) == last.glyph+(last.end-last.start)+1 {
					last.end++
					continue
				}
			}
			groups = append(groups, group{uint32(r), uint32(r), uint32(g)})
		}
		if len(groups) == 0 && layer > 0 {
			break
		}
		for len(groups) > maxReducedGroups {
			subtables = append(subtables, groups[:maxReducedGroups])
			groups = groups[maxReducedGroups:]
		}
		subtables = append(subtables, groups)
	}
	out := binary.BigEndian.AppendUint16(nil, 0)
	out = binary.BigEndian.AppendUint16(out, uint16(len(subtables)))
	offset := 4 + 8*len(subtables)
	for _, groups := range subtables {
		out = binary.BigEndian.AppendUint16(out, 3)
		out = binary.BigEndian.AppendUint16(out, 10)
		out = binary.BigEndian.AppendUint32(out, uint32(offset))
		offset += 16 + 12*len(groups)
	}
	for _, groups := range subtables {
		out = binary.BigEndian.AppendUint16(out, 12)
		out = binary.BigEndian.AppendUint16(out, 0)
		out = binary.BigEndian.AppendUint32(out, uint32(16+12*len(groups)))
		out = binary.BigEndian.AppendUint32(out, 0)
		out = binary.BigEndian.AppendUint32(out, uint32(len(groups)))
		for _, g := range groups {
			out = binary.BigEndian.AppendUint32(out, g.start)
			out = binary.BigEndian.AppendUint32(out, g.end)
			out = binary.BigEndian.AppendUint32(out, g.glyph)
		}
	}
	return out
}

// cmapCarrier parses cmap with the glyph count of sf, in a font of empty
// outlines whose other tables are as small as the parser accepts.
func cmapCarrier(sf *tdfont.SFNT, cmap []byte) (*tdfont.SFNT, error) {
	head, hhea, maxp := sf.Tables["head"], sf.Tables["hhea"], sf.Tables["maxp"]
	if len(head) < 54 || len(hhea) < 36 || len(maxp) < 6 {
		return nil, errNoCarrier
	}
	n := int(binary.BigEndian.Uint16(maxp[4:]))
	if n == 0 {
		return nil, errNoCarrier
	}
	head = slices.Clone(head)
	binary.BigEndian.PutUint16(head[50:], 0) // short loca
	hhea = slices.Clone(hhea)
	binary.BigEndian.PutUint16(hhea[34:], 1) // one long metric
	// A TrueType maxp, also for CFF outlines, whose maxp is shorter.
	maxp = binary.BigEndian.AppendUint32(make([]byte, 0, 32), 0x00010000)
	maxp = binary.BigEndian.AppendUint16(maxp, uint16(n))
	maxp = append(maxp, make([]byte, 26)...)
	tables := map[string][]byte{
		"cmap": cmap,
		"glyf": {},
		"head": head,
		"hhea": hhea,
		"hmtx": make([]byte, 4+2*(n-1)),
		"loca": make([]byte, 2*(n+1)),
		"maxp": maxp,
	}
	return parseCarrier(writeSFNT(0x00010000, tables))
}

func parseCarrier(data []byte) (sf *tdfont.SFNT, err error) {
	defer func() {
		if recover() != nil {
			sf, err = nil, errNoCarrier
		}
	}()
	return tdfont.ParseEmbeddedSFNT(data, 0)
}
