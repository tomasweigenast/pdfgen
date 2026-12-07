package subset

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// CID-keyed CFF fonts (Adobe Technical Note 5176, sections 18 and 19) keep
// their glyph programs in one CharStrings INDEX, but each glyph belongs to a
// Font DICT of the FDArray, chosen by FDSelect, with its own Private DICT and
// local subroutines. The charset maps glyph indices to CIDs.
//
// The subset is written here: glyph i of the subset gets CID i, so that the
// codes a PDF content stream shows (which are CIDs for a CIDFontType0 font,
// ISO 32000-1 section 9.7.4.2) select the glyphs in the order they are
// given, as they do in the other subsets. Only the Font DICTs of the glyphs
// kept are written.

// cidFontDict is a Font DICT of the FDArray.
type cidFontDict struct {
	entries []dictEntry
	private []dictEntry
	local   [][]byte
}

// cidCFF is a parsed CID-keyed CFF table.
type cidCFF struct {
	size        int    // of the table
	head        []byte // header and Name INDEX
	strings     []byte // String INDEX
	global      [][]byte
	top         []dictEntry
	charStrings [][]byte
	fdSelect    []byte // the Font DICT of each glyph
	fds         []cidFontDict
}

// parseCIDCFF parses a CID-keyed CFF table.
func parseCIDCFF(b []byte) (*cidCFF, error) {
	var l cffLayout
	if err := parseCFFHeader(b, &l); err != nil {
		return nil, err
	}
	c := &cidCFF{
		size:    len(b),
		head:    b[:l.topStart],
		strings: b[l.topEnd:l.stringsEnd],
		top:     l.top,
	}
	var err error
	if c.global, _, err = cffIndex(b, l.stringsEnd); err != nil {
		return nil, fmt.Errorf("global subroutines: %w", err)
	}
	charStrings, fdArray, fdSelect := -1, -1, -1
	for i, e := range l.top {
		switch {
		case e.op == cffOpROS && i != 0:
			return nil, errors.New("ROS is not the first Top DICT operator")
		case e.op == cffOpCharStrings && len(e.values) == 1:
			charStrings = e.values[0]
		case e.op == cffOpFDArray && len(e.values) == 1:
			fdArray = e.values[0]
		case e.op == cffOpFDSelect && len(e.values) == 1:
			fdSelect = e.values[0]
		}
	}
	if charStrings < 0 || fdArray < 0 || fdSelect < 0 {
		return nil, errors.New("CID-keyed CFF without CharStrings, FDArray or FDSelect")
	}
	if c.charStrings, _, err = cffIndex(b, charStrings); err != nil {
		return nil, fmt.Errorf("CharStrings: %w", err)
	}
	if len(c.charStrings) == 0 {
		return nil, errors.New("no glyphs")
	}

	dicts, _, err := cffIndex(b, fdArray)
	if err != nil {
		return nil, fmt.Errorf("FDArray: %w", err)
	}
	if len(dicts) == 0 || len(dicts) > 256 {
		return nil, fmt.Errorf("FDArray of %d Font DICTs", len(dicts))
	}
	c.fds = make([]cidFontDict, len(dicts))
	// Font DICTs may share their local subroutines: they are read once.
	locals := map[int][][]byte{}
	for i, d := range dicts {
		if c.fds[i], err = parseCIDFontDict(b, d, locals); err != nil {
			return nil, fmt.Errorf("Font DICT %d: %w", i, err)
		}
	}
	if c.fdSelect, err = parseFDSelect(b, fdSelect, len(c.charStrings), len(c.fds)); err != nil {
		return nil, err
	}
	return c, nil
}

func parseCIDFontDict(b, dict []byte, locals map[int][][]byte) (cidFontDict, error) {
	var fd cidFontDict
	var err error
	if fd.entries, err = parseDict(dict); err != nil {
		return fd, err
	}
	for _, e := range fd.entries {
		if e.op != cffOpPrivate || len(e.values) != 2 {
			continue
		}
		size, off := e.values[0], e.values[1]
		if size < 0 || off < 0 || off > len(b) || size > len(b)-off {
			return fd, errors.New("private DICT outside the table")
		}
		if fd.private, err = parseDict(b[off : off+size]); err != nil {
			return fd, fmt.Errorf("private DICT: %w", err)
		}
		for _, p := range fd.private {
			if p.op != cffOpSubrs || len(p.values) != 1 {
				continue
			}
			if p.values[0] < 0 {
				return fd, errors.New("bad local subroutines offset")
			}
			at := off + p.values[0]
			if local, ok := locals[at]; ok {
				fd.local = local
				continue
			}
			if fd.local, _, err = cffIndex(b, at); err != nil {
				return fd, fmt.Errorf("local subroutines: %w", err)
			}
			locals[at] = fd.local
		}
		return fd, nil
	}
	return fd, errors.New("no Private DICT")
}

// parseFDSelect returns the Font DICT index of each of n glyphs, all below
// fds.
func parseFDSelect(b []byte, off, n, fds int) ([]byte, error) {
	errBad := errors.New("bad FDSelect")
	if off >= len(b) {
		return nil, errBad
	}
	sel := make([]byte, n)
	switch b[off] {
	case 0:
		if off+1+n > len(b) {
			return nil, errBad
		}
		copy(sel, b[off+1:off+1+n])
	case 3:
		if off+3 > len(b) {
			return nil, errBad
		}
		ranges := int(binary.BigEndian.Uint16(b[off+1:]))
		at := off + 3
		if ranges == 0 || at+3*ranges+2 > len(b) {
			return nil, errBad
		}
		for r := 0; r < ranges; r++ {
			first := int(binary.BigEndian.Uint16(b[at:]))
			fd := b[at+2]
			next := int(binary.BigEndian.Uint16(b[at+3:])) // the sentinel after the last range
			if (r == 0 && first != 0) || next < first {
				return nil, errBad
			}
			for g := first; g < min(next, n); g++ {
				sel[g] = fd
			}
			at += 3
		}
		if int(binary.BigEndian.Uint16(b[at:])) < n {
			return nil, errBad
		}
	default:
		return nil, fmt.Errorf("FDSelect format %d", b[off])
	}
	for _, fd := range sel {
		if int(fd) >= fds {
			return nil, errBad
		}
	}
	return sel, nil
}

// subset returns a CID-keyed CFF table with the glyphs, in order. Glyph i
// gets CID i. Unless opts keeps the charstrings as they are, they are
// flattened and the table has no subroutines.
func (c *cidCFF) subset(glyphs []uint16, opts Options) ([]byte, error) {
	n := len(glyphs)
	if n > 0xFFFF {
		return nil, fmt.Errorf("%d glyphs in a CFF subset", n)
	}
	keep := opts.KeepCharStrings && !opts.Blank

	// Font DICTs are renumbered in the order their glyphs come.
	var used []int
	renumber := make(map[int]byte, len(c.fds))
	fdOf := make([]byte, n)
	charStrings := make([][]byte, n)
	var budget flattenBudget
	var notdef []byte
	// Glyph programs, and subroutines, can be written more than once: .notdef
	// for each missing character, and subroutines shared by Font DICTs. Their
	// total is bounded so that a small font cannot make a huge subset.
	size, limit := 0, c.size+maxFlattenedSize
	grow := func(n int) error {
		if size += n; size > limit {
			return fmt.Errorf("%w: CFF subset larger than %d bytes", ErrUnsupported, limit)
		}
		return nil
	}
	for i, g := range glyphs {
		if int(g) >= len(c.charStrings) {
			return nil, fmt.Errorf("glyph %d outside the CharStrings INDEX", g)
		}
		old := int(c.fdSelect[g])
		fd, ok := renumber[old]
		if !ok {
			fd = byte(len(used))
			renumber[old] = fd
			used = append(used, old)
		}
		fdOf[i] = fd

		switch {
		case opts.Blank || (g == 0 && !opts.KeepNotdef):
			charStrings[i] = []byte{14} // endchar
		case keep:
			charStrings[i] = c.charStrings[g]
		case g == 0 && notdef != nil:
			charStrings[i] = notdef
		default:
			cs, err := budget.flatten(c.charStrings[g], cffSubrs{c.global, c.fds[old].local}, opts.Hinting)
			if err != nil {
				return nil, fmt.Errorf("glyph %d: %w", g, err)
			}
			if g == 0 {
				notdef = cs
			}
			charStrings[i] = cs
		}
		if err := grow(len(charStrings[i])); err != nil {
			return nil, err
		}
	}

	// Private DICTs, each followed by its local subroutines when they are
	// kept. The offset of the subroutines is relative to the Private DICT,
	// which they follow.
	privates := make([][]byte, len(used))
	locals := make([][]byte, len(used))
	for j, old := range used {
		fd := c.fds[old]
		var p []byte
		for _, e := range fd.private {
			if e.op != cffOpSubrs {
				p = appendDictEntry(append(p, e.operands...), e.op)
			}
		}
		if keep && len(fd.local) > 0 {
			const subrsEntry = 6 // a fixed-width integer and the operator
			p = appendDictEntry(fixedInt(p, len(p)+subrsEntry), cffOpSubrs)
			locals[j] = writeCFFIndex(fd.local)
			if err := grow(len(locals[j])); err != nil {
				return nil, err
			}
		}
		privates[j] = p
	}

	fdArray := func(at int) []byte {
		dicts := make([][]byte, len(used))
		for j, old := range used {
			var d []byte
			for _, e := range c.fds[old].entries {
				operands := e.operands
				if e.op == cffOpPrivate {
					operands = fixedInt(fixedInt(nil, len(privates[j])), at)
				}
				d = appendDictEntry(append(d, operands...), e.op)
			}
			dicts[j] = d
			at += len(privates[j]) + len(locals[j])
		}
		return writeCFFIndex(dicts)
	}

	charset := []byte{0} // format 0, no glyph but .notdef
	if n > 1 {
		// Format 2, one range of CIDs 1 to n-1.
		charset = []byte{2, 0, 1, byte((n - 2) >> 8), byte(n - 2)}
	}

	fdSelect := []byte{3, 0, 0}
	ranges := 0
	for i, fd := range fdOf {
		if i == 0 || fd != fdOf[i-1] {
			fdSelect = binary.BigEndian.AppendUint16(fdSelect, uint16(i))
			fdSelect = append(fdSelect, fd)
			ranges++
		}
	}
	binary.BigEndian.PutUint16(fdSelect[1:], uint16(ranges))
	fdSelect = binary.BigEndian.AppendUint16(fdSelect, uint16(n))

	charStringsIndex := writeCFFIndex(charStrings)
	global := []byte{0, 0}
	if keep {
		global = writeCFFIndex(c.global)
	}

	// Offsets are written with fixed-width operands, so that the size of
	// the Top DICT does not depend on them.
	top := func(charsetAt, fdSelectAt, charStringsAt, fdArrayAt int) []byte {
		var d []byte
		hasCharset, hasCount := false, false
		for _, e := range c.top {
			operands := e.operands
			switch e.op {
			case cffOpCharset:
				operands, hasCharset = fixedInt(nil, charsetAt), true
			case cffOpFDSelect:
				operands = fixedInt(nil, fdSelectAt)
			case cffOpCharStrings:
				operands = fixedInt(nil, charStringsAt)
			case cffOpFDArray:
				operands = fixedInt(nil, fdArrayAt)
			case cffOpCIDCount:
				operands, hasCount = fixedInt(nil, n), true
			case cffOpEncoding, cffOpPrivate, cffOpUniqueID, cffOpXUID, cffOpUIDBase:
				// Not for CID-keyed fonts, or identifying the whole font
				// rather than this subset.
				continue
			}
			d = appendDictEntry(append(d, operands...), e.op)
		}
		if !hasCharset {
			d = appendDictEntry(fixedInt(d, charsetAt), cffOpCharset)
		}
		if !hasCount {
			d = appendDictEntry(fixedInt(d, n), cffOpCIDCount)
		}
		return writeCFFIndex([][]byte{d})
	}

	at := len(c.head) + len(top(0, 0, 0, 0)) + len(c.strings) + len(global)
	charsetAt := at
	at += len(charset)
	fdSelectAt := at
	at += len(fdSelect)
	charStringsAt := at
	at += len(charStringsIndex)
	fdArrayAt := at
	at += len(fdArray(0))

	out := append([]byte(nil), c.head...)
	out = append(out, top(charsetAt, fdSelectAt, charStringsAt, fdArrayAt)...)
	out = append(out, c.strings...)
	out = append(out, global...)
	out = append(out, charset...)
	out = append(out, fdSelect...)
	out = append(out, charStringsIndex...)
	out = append(out, fdArray(at)...)
	for j := range privates {
		out = append(out, privates[j]...)
		out = append(out, locals[j]...)
	}
	return out, nil
}

// placeholderCFF returns a name-keyed CFF table of n empty glyphs. It stands
// for a CID-keyed table while the other tables of a font are subset.
func placeholderCFF(n int) []byte {
	header := []byte{1, 0, 4, 4}
	name := writeCFFIndex([][]byte{[]byte("CID")})
	top := func(charStrings int) []byte {
		return writeCFFIndex([][]byte{appendDictEntry(fixedInt(nil, charStrings), cffOpCharStrings)})
	}
	at := len(header) + len(name) + len(top(0)) + 2 + 2
	items := make([][]byte, n)
	for i := range items {
		items[i] = []byte{14}
	}
	out := append(header, name...)
	out = append(out, top(at)...)
	out = append(out, 0, 0, 0, 0) // no strings, no global subroutines
	return append(out, writeCFFIndex(items)...)
}
