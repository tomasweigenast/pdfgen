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
	// privateAt and localAt are the offsets of the Private DICT and of the
	// local subroutines (-1 without) in the table. Font DICTs may share
	// them, and so do the Font DICTs of a subset.
	privateAt, privateSize, localAt int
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
	// Font DICTs may share their local subroutines: they are read once. The
	// INDEXes read are bounded by the table size, as they would be if they
	// did not overlap, so that a small table cannot hold many large ones.
	locals := map[int][][]byte{}
	for i, d := range dicts {
		if c.fds[i], err = parseCIDFontDict(b, d, locals); err != nil {
			return nil, fmt.Errorf("Font DICT %d: %w", i, err)
		}
	}
	if err := checkLocals(locals, len(b)); err != nil {
		return nil, err
	}
	if c.fdSelect, err = parseFDSelect(b, fdSelect, len(c.charStrings), len(c.fds)); err != nil {
		return nil, err
	}
	return c, nil
}

func parseCIDFontDict(b, dict []byte, locals map[int][][]byte) (cidFontDict, error) {
	fd := cidFontDict{localAt: -1}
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
		fd.privateAt, fd.privateSize = off, size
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
			fd.localAt = at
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

// checkLocals rejects local subroutine INDEXes with more items in all than a
// table of size bytes holds without overlapping them.
func checkLocals(locals map[int][][]byte, size int) error {
	items := 0
	for _, local := range locals {
		if items += len(local) + 1; items > size {
			return errors.New("overlapping local subroutines")
		}
	}
	return nil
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
	return c.write(glyphs, opts, nil, len(glyphs))
}

// write is subset with the given charset and CIDCount, or a charset giving
// each glyph its index as CID when charset is nil.
func (c *cidCFF) write(glyphs []uint16, opts Options, charset []byte, cidCount int) ([]byte, error) {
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
	// Every glyph program is written once, except .notdef, written for each
	// missing character. Past a bound, as with a large .notdef and many
	// missing characters, the next copies are empty.
	size, limit := 0, c.size+maxFlattenedSize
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
		case g == 0 && notdef != nil:
			charStrings[i] = notdef
			if size+len(notdef) > limit {
				charStrings[i] = []byte{14}
			}
		case keep:
			charStrings[i] = c.charStrings[g]
		default:
			cs, err := budget.flatten(c.charStrings[g], cffSubrs{c.global, c.fds[old].local}, opts.Hinting)
			if err != nil {
				return nil, fmt.Errorf("glyph %d: %w", g, err)
			}
			charStrings[i] = cs
		}
		if g == 0 && notdef == nil && !opts.Blank && opts.KeepNotdef {
			notdef = charStrings[i]
		}
		size += len(charStrings[i])
	}

	// Private DICTs and local subroutines are written once each, however
	// many Font DICTs share them: Private DICTs after the FDArray, then the
	// subroutines. The offset of the subroutines is relative to their
	// Private DICT.
	privateOf := make([]int, len(used))
	localOf := make([]int, len(used))
	var privateSrc, localSrc []int
	type span struct{ at, size int }
	privateIndex, localIndex := map[span]int{}, map[int]int{}
	for j, old := range used {
		fd := c.fds[old]
		pi, ok := privateIndex[span{fd.privateAt, fd.privateSize}]
		if !ok {
			pi = len(privateSrc)
			privateIndex[span{fd.privateAt, fd.privateSize}] = pi
			privateSrc = append(privateSrc, old)
		}
		privateOf[j] = pi
		localOf[j] = -1
		if keep && len(fd.local) > 0 {
			li, ok := localIndex[fd.localAt]
			if !ok {
				li = len(localSrc)
				localIndex[fd.localAt] = li
				localSrc = append(localSrc, old)
			}
			localOf[j] = li
		}
	}
	// A Private DICT shared by Font DICTs points to the same subroutines in
	// all of them, as it does in the source.
	privateLocal := make([]int, len(privateSrc))
	for i := range privateLocal {
		privateLocal[i] = -1
	}
	for j := range used {
		privateLocal[privateOf[j]] = localOf[j]
	}
	private := func(i, at int, locals []int) []byte {
		var p []byte
		for _, e := range c.fds[privateSrc[i]].private {
			if e.op != cffOpSubrs {
				p = appendDictEntry(append(p, e.operands...), e.op)
			}
		}
		if li := privateLocal[i]; li >= 0 {
			p = appendDictEntry(fixedInt(p, locals[li]-at), cffOpSubrs)
		}
		return p
	}
	privateSize := make([]int, len(privateSrc))
	for i := range privateSrc {
		privateSize[i] = len(private(i, 0, make([]int, len(localSrc))))
	}
	localIndexes := make([][]byte, len(localSrc))
	for i, old := range localSrc {
		localIndexes[i] = writeCFFIndex(c.fds[old].local)
	}

	fdArray := func(privateAt []int) []byte {
		dicts := make([][]byte, len(used))
		for j, old := range used {
			var d []byte
			for _, e := range c.fds[old].entries {
				operands := e.operands
				if e.op == cffOpPrivate {
					pi := privateOf[j]
					operands = fixedInt(fixedInt(nil, privateSize[pi]), privateAt[pi])
				}
				d = appendDictEntry(append(d, operands...), e.op)
			}
			dicts[j] = d
		}
		return writeCFFIndex(dicts)
	}

	if charset == nil {
		charset = []byte{0} // format 0, no glyph but .notdef
		if n > 1 {
			// Format 2, one range of CIDs 1 to n-1.
			charset = []byte{2, 0, 1, byte((n - 2) >> 8), byte(n - 2)}
		}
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
				operands, hasCount = fixedInt(nil, cidCount), true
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
			d = appendDictEntry(fixedInt(d, cidCount), cffOpCIDCount)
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
	at += len(fdArray(make([]int, len(privateSrc))))
	privateAt := make([]int, len(privateSrc))
	for i := range privateSrc {
		privateAt[i] = at
		at += privateSize[i]
	}
	localAt := make([]int, len(localSrc))
	for i := range localSrc {
		localAt[i] = at
		at += len(localIndexes[i])
	}

	out := append([]byte(nil), c.head...)
	out = append(out, top(charsetAt, fdSelectAt, charStringsAt, fdArrayAt)...)
	out = append(out, c.strings...)
	out = append(out, global...)
	out = append(out, charset...)
	out = append(out, fdSelect...)
	out = append(out, charStringsIndex...)
	out = append(out, fdArray(privateAt)...)
	for i := range privateSrc {
		out = append(out, private(i, privateAt[i], localAt)...)
	}
	for _, l := range localIndexes {
		out = append(out, l...)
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

// CIDs returns the CID of each glyph of the face at index when its outlines
// are CID-keyed CFF, as its charset gives them, and nil for other fonts. A
// PDF CIDFontType0 font that embeds the font whole selects glyphs by these
// CIDs (ISO 32000-1 section 9.7.4.2).
func CIDs(data []byte, index int) ([]uint16, error) {
	tables, _, err := readTables(data, index)
	if err != nil {
		// Not an sfnt this package reads, let alone a CID-keyed one.
		return nil, nil
	}
	table, ok := tables["CFF "]
	if !ok || !isCIDKeyed(table) {
		return nil, nil
	}
	return cidCharset(table)
}

// IsCIDKeyed reports whether the outlines of the face at index are
// CID-keyed CFF.
func IsCIDKeyed(data []byte, index int) bool {
	tables, _, err := readTables(data, index)
	if err != nil {
		return false
	}
	table, ok := tables["CFF "]
	return ok && isCIDKeyed(table)
}

// cidCharset returns the CIDs of the glyphs of a CID-keyed CFF table.
func cidCharset(table []byte) ([]uint16, error) {
	var l cffLayout
	if err := parseCFFHeader(table, &l); err != nil {
		return nil, err
	}
	charset, charStrings := -1, -1
	for _, e := range l.top {
		switch {
		case e.op == cffOpCharset && len(e.values) == 1:
			charset = e.values[0]
		case e.op == cffOpCharStrings && len(e.values) == 1:
			charStrings = e.values[0]
		}
	}
	if charset <= 2 || charStrings < 0 {
		return nil, errors.New("CID-keyed CFF without a charset")
	}
	items, _, err := cffIndex(table, charStrings)
	if err != nil {
		return nil, fmt.Errorf("CharStrings: %w", err)
	}
	raw, err := cffCharset(table, charset, len(items))
	if err != nil {
		return nil, err
	}
	cids := make([]uint16, 1, len(items))
	switch raw[0] {
	case 0:
		for i := 1; i+1 < len(raw); i += 2 {
			cids = append(cids, binary.BigEndian.Uint16(raw[i:]))
		}
	default:
		size := 3 // first CID, then the count left in one byte or two
		if raw[0] == 2 {
			size = 4
		}
		for i := 1; i+size <= len(raw); i += size {
			first := int(binary.BigEndian.Uint16(raw[i:]))
			left := int(raw[i+2])
			if size == 4 {
				left = int(binary.BigEndian.Uint16(raw[i+2:]))
			}
			if first+left > 0xFFFF {
				return nil, errors.New("bad charset")
			}
			for cid := first; cid <= first+left && len(cids) < len(items); cid++ {
				cids = append(cids, uint16(cid))
			}
		}
	}
	if len(cids) != len(items) {
		return nil, errors.New("bad charset")
	}
	return cids, nil
}
