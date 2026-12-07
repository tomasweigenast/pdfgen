package subset

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
)

// CFF2 tables (OpenType "CFF2 — Compact Font Format (CFF) Version 2") are
// converted to CID-keyed CFF tables at an instance of the font: blend
// operators in charstrings and Private DICTs are resolved with the scalars
// of the item variation store, subroutines are inlined, and the charstrings
// get the endchar operator CFF requires. Glyph i of the result has CID i.
//
// As in fontTools, coordinates are made absolute, rounded
// half up and made relative again, so that rounding errors do not add up
// along a contour.

const (
	cff2OpVarStore  = 24
	cff2OpVsindex   = 22
	cff2OpBlend     = 23
	cffOpFontMatrix = 1207
	// maxCFF2Stack is the argument stack limit of CFF2 charstrings.
	maxCFF2Stack = 513
)

type cff2Table struct {
	fontMatrix  []byte // operands of the Top DICT FontMatrix, or nil
	global      [][]byte
	charStrings [][]byte
	fdSelect    []byte
	fds         []cff2FontDict
	store       *itemStore
	scalars     map[int][]float64 // blendScalars, by vsindex
	ops         int               // operations run converting charstrings
}

type cff2FontDict struct {
	private []byte
	local   [][]byte
	// vsindex selects the item variation data of the glyphs of the Font
	// DICT, unless they select another.
	vsindex int
}

// cff2Index parses a CFF2 INDEX, whose count has 32 bits.
func cff2Index(b []byte, off int) ([][]byte, error) {
	if off < 0 || off+4 > len(b) {
		return nil, errors.New("INDEX outside the table")
	}
	count := int(binary.BigEndian.Uint32(b[off:]))
	if count == 0 {
		return nil, nil
	}
	// No CFF2 INDEX, of glyphs, subroutines or Font DICTs, has a use for
	// more items.
	if count > 1<<16 {
		return nil, errors.New("INDEX of too many items")
	}
	if off+5 > len(b) {
		return nil, errors.New("truncated INDEX")
	}
	offSize := int(b[off+4])
	if offSize < 1 || offSize > 4 {
		return nil, errors.New("bad INDEX offset size")
	}
	start := off + 5
	if count+1 > (len(b)-start)/offSize {
		return nil, errors.New("truncated INDEX")
	}
	dataStart := start + (count+1)*offSize - 1
	read := func(i int) int {
		v := 0
		for _, c := range b[start+i*offSize : start+(i+1)*offSize] {
			v = v<<8 | int(c)
		}
		return v
	}
	items := make([][]byte, count)
	prev := read(0)
	if prev != 1 {
		return nil, errors.New("bad INDEX offsets")
	}
	for i := range items {
		next := read(i + 1)
		if next < prev || dataStart+next > len(b) {
			return nil, errors.New("bad INDEX offsets")
		}
		items[i] = b[dataStart+prev : dataStart+next]
		prev = next
	}
	return items, nil
}

// cff2Entry is a DICT entry with its operands decoded, and blends resolved.
type cff2Entry struct {
	op   int
	args []float64
	raw  []byte // the operands as written
	// deltas are the interpolated deltas the blends added to args, nil
	// without blends.
	deltas []float64
}

// parseCFF2Dict parses a CFF2 DICT. blend resolves the blend operator with
// the item variation data selected by vsindex; nil rejects it.
func parseCFF2Dict(b []byte, blend func(vsindex int) ([]float64, bool)) ([]cff2Entry, error) {
	var entries []cff2Entry
	// stack holds the operands, and deltas what blends add to them.
	var stack, deltas []float64
	start, blended, vsindex := 0, false, 0
	push := func(v float64) {
		stack, deltas = append(stack, v), append(deltas, 0)
	}
	for i := 0; i < len(b); {
		b0 := int(b[i])
		switch {
		case b0 <= 24:
			op, n := b0, 1
			if b0 == 12 {
				if i+1 >= len(b) {
					return nil, errors.New("truncated DICT")
				}
				op, n = 1200+int(b[i+1]), 2
			}
			switch op {
			case cff2OpBlend:
				if blend == nil || len(stack) < 1 {
					return nil, errors.New("unexpected blend")
				}
				scalars, ok := blend(vsindex)
				if !ok {
					return nil, errors.New("bad vsindex")
				}
				base, values, sums, err := blendParts(stack, scalars)
				if err != nil {
					return nil, err
				}
				stack, deltas = append(stack[:base], values...), append(deltas[:base], sums...)
				blended = true
			case cff2OpVsindex:
				if len(stack) != 1 {
					return nil, errors.New("bad vsindex")
				}
				vsindex = dictIndex(stack[0])
				entries = append(entries, cff2Entry{op: op, args: []float64{stack[0]}})
				stack, deltas, start = nil, nil, i+n
			default:
				e := cff2Entry{op: op, args: stack, raw: b[start:i]}
				if blended {
					e.deltas = deltas
					e.args = make([]float64, len(stack))
					for k := range stack {
						e.args[k] = stack[k] + deltas[k]
					}
				}
				entries = append(entries, e)
				stack, deltas, start, blended = nil, nil, i+n, false
			}
			i += n
		case b0 == 28:
			if i+3 > len(b) {
				return nil, errors.New("truncated DICT")
			}
			push(float64(int16(binary.BigEndian.Uint16(b[i+1:]))))
			i += 3
		case b0 == 29:
			if i+5 > len(b) {
				return nil, errors.New("truncated DICT")
			}
			push(float64(int32(binary.BigEndian.Uint32(b[i+1:]))))
			i += 5
		case b0 == 30:
			v, n, err := dictReal(b[i+1:])
			if err != nil {
				return nil, err
			}
			push(v)
			i += 1 + n
		case b0 >= 32 && b0 <= 246:
			push(float64(b0 - 139))
			i++
		case b0 >= 247 && b0 <= 254:
			if i+2 > len(b) {
				return nil, errors.New("truncated DICT")
			}
			v := (b0-247)*256 + int(b[i+1]) + 108
			if b0 >= 251 {
				v = -(b0-251)*256 - int(b[i+1]) - 108
			}
			push(float64(v))
			i += 2
		default:
			return nil, errors.New("bad DICT operand")
		}
		if len(stack) > maxCFF2Stack {
			return nil, errors.New("DICT stack overflow")
		}
	}
	return entries, nil
}

// blendParts reads the operands of a blend operator on top of stack: n
// default values, their n×k deltas and n. It returns where they start, the
// defaults and the interpolated deltas.
func blendParts(stack, scalars []float64) (base int, values, sums []float64, err error) {
	n := dictIndex(stack[len(stack)-1])
	stack = stack[:len(stack)-1]
	k := len(scalars)
	if n < 0 || n > len(stack) || n*(k+1) > len(stack) {
		return 0, nil, nil, errors.New("blend operands")
	}
	base = len(stack) - n*(k+1)
	values = append([]float64(nil), stack[base:base+n]...)
	deltas := stack[base+n:]
	sums = make([]float64, n)
	for i := range sums {
		for j, s := range scalars {
			sums[i] += deltas[i*k+j] * s
		}
	}
	return base, values, sums, nil
}

// applyBlend replaces the operands of a blend operator, on top of stack, by
// their values at the instance.
func applyBlend(stack, scalars []float64) ([]float64, error) {
	base, values, sums, err := blendParts(stack, scalars)
	if err != nil {
		return nil, err
	}
	for i := range values {
		values[i] += sums[i]
	}
	return append(stack[:base], values...), nil
}

// dictReal decodes a real DICT operand, after its 30 prefix.
func dictReal(b []byte) (float64, int, error) {
	var s []byte
	for i, c := range b {
		for _, nib := range []byte{c >> 4, c & 0xF} {
			switch {
			case nib <= 9:
				s = append(s, '0'+nib)
			case nib == 0xA:
				s = append(s, '.')
			case nib == 0xB:
				s = append(s, 'E')
			case nib == 0xC:
				s = append(s, 'E', '-')
			case nib == 0xE:
				s = append(s, '-')
			case nib == 0xF:
				v, err := strconv.ParseFloat(string(s), 64)
				if err != nil {
					if len(s) == 0 {
						return 0, i + 1, nil
					}
					return 0, 0, errors.New("bad real operand")
				}
				return v, i + 1, nil
			default:
				return 0, 0, errors.New("bad real operand")
			}
		}
		if len(s) > 64 {
			return 0, 0, errors.New("bad real operand")
		}
	}
	return 0, 0, errors.New("truncated real operand")
}

// appendDictNumber appends v as a DICT operand.
func appendDictNumber(dst []byte, v float64) []byte {
	if v == math.Trunc(v) && math.Abs(v) <= math.MaxInt32 {
		n := int(v)
		switch {
		case n >= -107 && n <= 107:
			return append(dst, byte(n+139))
		case n >= 108 && n <= 1131:
			n -= 108
			return append(dst, byte(n>>8+247), byte(n))
		case n >= -1131 && n <= -108:
			n = -n - 108
			return append(dst, byte(n>>8+251), byte(n))
		case n >= math.MinInt16 && n <= math.MaxInt16:
			return binary.BigEndian.AppendUint16(append(dst, 28), uint16(int16(n)))
		}
		return binary.BigEndian.AppendUint32(append(dst, 29), uint32(int32(n)))
	}
	s := strconv.FormatFloat(v, 'g', 10, 64)
	var nibs []byte
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			nibs = append(nibs, c-'0')
		case c == '.':
			nibs = append(nibs, 0xA)
		case c == '-':
			nibs = append(nibs, 0xE)
		case c == 'e':
			if i+1 < len(s) && s[i+1] == '-' {
				nibs = append(nibs, 0xC)
				i++
			} else {
				nibs = append(nibs, 0xB)
				if i+1 < len(s) && s[i+1] == '+' {
					i++
				}
			}
		}
	}
	nibs = append(nibs, 0xF)
	if len(nibs)%2 == 1 {
		nibs = append(nibs, 0xF)
	}
	dst = append(dst, 30)
	for i := 0; i < len(nibs); i += 2 {
		dst = append(dst, nibs[i]<<4|nibs[i+1])
	}
	return dst
}

// parseCFF2 reads a CFF2 table, with the region scalars of its item
// variation store at the normalized coordinates of axes.
func parseCFF2(b []byte, axes []axis) (*cff2Table, error) {
	if len(b) < 5 || b[0] != 2 {
		return nil, errors.New("CFF2 version")
	}
	headerSize := int(b[2])
	topLen := int(binary.BigEndian.Uint16(b[3:]))
	if headerSize < 5 || headerSize+topLen > len(b) {
		return nil, errors.New("truncated CFF2 header")
	}
	top, err := parseCFF2Dict(b[headerSize:headerSize+topLen], nil)
	if err != nil {
		return nil, fmt.Errorf("top DICT: %w", err)
	}
	t := &cff2Table{}
	if t.global, err = cff2Index(b, headerSize+topLen); err != nil {
		return nil, fmt.Errorf("global subroutines: %w", err)
	}
	charStrings, fdArray, fdSelect, varStore := -1, -1, -1, -1
	for _, e := range top {
		offset := -1
		if len(e.args) == 1 {
			offset = dictIndex(e.args[0])
		}
		switch e.op {
		case cffOpCharStrings:
			charStrings = offset
		case cffOpFDArray:
			fdArray = offset
		case cffOpFDSelect:
			fdSelect = offset
		case cff2OpVarStore:
			if varStore = offset; offset < 0 {
				return nil, errors.New("bad VarStore offset")
			}
		case cffOpFontMatrix:
			t.fontMatrix = e.raw
		}
	}
	if charStrings < 0 || fdArray < 0 {
		return nil, errors.New("CFF2 without CharStrings or FDArray")
	}
	if t.charStrings, err = cff2Index(b, charStrings); err != nil {
		return nil, fmt.Errorf("CharStrings: %w", err)
	}
	n := len(t.charStrings)
	if n == 0 || n > 0xFFFF {
		return nil, fmt.Errorf("%d glyphs", n)
	}
	if varStore >= 0 {
		if varStore+2 > len(b) {
			return nil, errors.New("VarStore outside the table")
		}
		size := int(binary.BigEndian.Uint16(b[varStore:]))
		if varStore+2+size > len(b) {
			return nil, errors.New("VarStore outside the table")
		}
		if t.store, err = parseItemStore(b[varStore+2:varStore+2+size], axes); err != nil {
			return nil, fmt.Errorf("VarStore: %w", err)
		}
	}
	dicts, err := cff2Index(b, fdArray)
	if err != nil {
		return nil, fmt.Errorf("FDArray: %w", err)
	}
	if len(dicts) == 0 || len(dicts) > 256 {
		return nil, fmt.Errorf("FDArray of %d Font DICTs", len(dicts))
	}
	t.fds = make([]cff2FontDict, len(dicts))
	locals := map[int][][]byte{}
	for i, d := range dicts {
		entries, err := parseCFF2Dict(d, nil)
		if err != nil {
			return nil, fmt.Errorf("Font DICT %d: %w", i, err)
		}
		for _, e := range entries {
			if e.op != cffOpPrivate || len(e.args) != 2 {
				continue
			}
			size, at := dictIndex(e.args[0]), dictIndex(e.args[1])
			if size < 0 || at < 0 || at+size > len(b) {
				return nil, fmt.Errorf("Font DICT %d: Private DICT outside the table", i)
			}
			fd := &t.fds[i]
			fd.private = b[at : at+size]
			private, err := parseCFF2Dict(fd.private, t.blendScalars)
			if err != nil {
				return nil, fmt.Errorf("Font DICT %d: Private DICT: %w", i, err)
			}
			for _, pe := range private {
				if pe.op == cff2OpVsindex {
					fd.vsindex = dictIndex(pe.args[0])
				}
				if pe.op != cffOpSubrs || len(pe.args) != 1 {
					continue
				}
				off := at + dictIndex(pe.args[0])
				if off < at {
					return nil, fmt.Errorf("Font DICT %d: bad subroutines offset", i)
				}
				if l, ok := locals[off]; ok {
					fd.local = l
				} else if fd.local, err = cff2Index(b, off); err != nil {
					return nil, fmt.Errorf("Font DICT %d: subroutines: %w", i, err)
				} else {
					locals[off] = fd.local
				}
			}
		}
	}
	// Distinct local subroutine INDEXes hold at most as many items as the
	// table has bytes, as they would if they did not overlap.
	if err := checkLocals(locals, len(b)); err != nil {
		return nil, err
	}
	if fdSelect >= 0 {
		if t.fdSelect, err = parseCFF2FDSelect(b, fdSelect, n, len(t.fds)); err != nil {
			return nil, err
		}
	} else if len(t.fds) == 1 {
		t.fdSelect = make([]byte, n)
	} else {
		return nil, errors.New("CFF2 with several Font DICTs and no FDSelect")
	}
	return t, nil
}

// parseCFF2FDSelect reads FDSelect formats 0 and 3, shared with CFF, and 4,
// which has 32-bit glyph indices.
func parseCFF2FDSelect(b []byte, off, n, fds int) ([]byte, error) {
	if off < len(b) && b[off] != 4 {
		return parseFDSelect(b, off, n, fds)
	}
	errBad := errors.New("bad FDSelect")
	if off+5 > len(b) {
		return nil, errBad
	}
	ranges := int(binary.BigEndian.Uint32(b[off+1:]))
	at := off + 5
	if ranges < 1 || ranges > (len(b)-at-4)/6 {
		return nil, errBad
	}
	sel := make([]byte, n)
	for r := 0; r < ranges; r++ {
		first := int(binary.BigEndian.Uint32(b[at:]))
		fd := int(binary.BigEndian.Uint16(b[at+4:]))
		next := int(binary.BigEndian.Uint32(b[at+6:])) // the next range, or the sentinel
		if fd >= fds || next < first || (r == 0 && first != 0) {
			return nil, errBad
		}
		for g := first; g < next && g < n; g++ {
			sel[g] = byte(fd)
		}
		at += 6
	}
	if int(binary.BigEndian.Uint32(b[at:])) < n {
		return nil, errBad
	}
	return sel, nil
}

// blendScalars returns the region scalars of item variation data vsindex.
func (t *cff2Table) blendScalars(vsindex int) ([]float64, bool) {
	if t.store == nil {
		return nil, vsindex == 0
	}
	if s, ok := t.scalars[vsindex]; ok {
		return s, true
	}
	s, ok := t.store.regionScalars(vsindex)
	if ok {
		if t.scalars == nil {
			t.scalars = map[int][]float64{}
		}
		t.scalars[vsindex] = s
	}
	return s, ok
}

// dictIndex converts a DICT operand used as an offset, size or index, and
// gives -1 for one that is negative or too large to be any of them.
func dictIndex(v float64) int {
	if !(v >= 0 && v <= math.MaxInt32) {
		return -1
	}
	return int(v)
}

// toCID returns the CID-keyed CFF table of the instance, with the
// charstrings of the glyphs of keep (all of them with all) converted and
// the others empty.
func (t *cff2Table) toCID(keep []uint16, all bool, advances []int) (*cidCFF, error) {
	n := len(t.charStrings)
	// CFF2 charstrings have no width; the converted ones start with the
	// advance of their glyph, as the Private DICT keeps nominalWidthX at 0.
	width := func(g int) []byte {
		w := 0
		if g < len(advances) {
			w = advances[g]
		}
		if out, err := appendCharStringInt(nil, w); err == nil {
			return out
		}
		// Too large for an integer operand: a 16.16 fixed number.
		return binary.BigEndian.AppendUint32([]byte{255}, uint32(int32(min(w, math.MaxInt16))<<16))
	}
	charStrings := make([][]byte, n)
	for i := range charStrings {
		charStrings[i] = []byte{14}
	}
	// A glyph whose charstring cannot be run, or past the size bound, is
	// left empty rather than failing the whole font.
	size := 0
	convert := func(g int) {
		w := width(g)
		charStrings[g] = append(w, 14)
		cs, err := t.convertCharString(g)
		if err != nil || size+len(w)+len(cs) > maxFlattenedSize {
			return
		}
		charStrings[g] = append(w, cs...)
		size += len(w) + len(cs)
	}
	glyphs := keep
	if all {
		glyphs = make([]uint16, n)
		for g := range glyphs {
			glyphs[g] = uint16(g)
		}
	}
	for _, g := range glyphs {
		if int(g) < n {
			convert(int(g))
		}
	}

	c := &cidCFF{
		size:        size,
		head:        append([]byte{1, 0, 4, 4}, writeCFFIndex([][]byte{[]byte("Instance")})...),
		strings:     writeCFFIndex([][]byte{[]byte("Adobe"), []byte("Identity")}),
		charStrings: charStrings,
		fdSelect:    t.fdSelect,
		fds:         make([]cidFontDict, len(t.fds)),
	}
	// ROS Adobe-Identity-0: the two strings are the first after the 391
	// standard ones.
	ros := appendDictNumber(appendDictNumber(appendDictNumber(nil, 391), 392), 0)
	c.top = []dictEntry{{op: cffOpROS, operands: ros}}
	if t.fontMatrix != nil {
		c.top = append(c.top, dictEntry{op: cffOpFontMatrix, operands: t.fontMatrix})
	}
	for _, op := range []int{cffOpCharStrings, cffOpFDArray, cffOpFDSelect} {
		c.top = append(c.top, dictEntry{op: op, operands: fixedInt(nil, 0)})
	}
	for i, fd := range t.fds {
		private, err := t.convertPrivate(fd.private)
		if err != nil {
			return nil, fmt.Errorf("Font DICT %d: %w", i, err)
		}
		c.fds[i] = cidFontDict{
			entries:   []dictEntry{{op: cffOpPrivate, operands: fixedInt(fixedInt(nil, 0), 0)}},
			private:   private,
			privateAt: i, privateSize: 0, localAt: -1,
		}
	}
	return c, nil
}

// Private DICT operators whose operands are delta-encoded arrays, and those
// whose blended values are not rounded.
var (
	deltaPrivateOps   = map[int]bool{6: true, 7: true, 8: true, 9: true, 1212: true, 1213: true}
	unroundPrivateOps = map[int]bool{1209: true, 1218: true, 10: true, 11: true, 1212: true, 1213: true}
)

// convertPrivate returns the entries of a CFF Private DICT for a CFF2 one,
// without vsindex and subroutines. As in fontTools, a blended
// value is its default plus its rounded delta, taken on absolute values for
// delta-encoded arrays; stem widths, BlueScale and ExpansionFactor are not
// rounded.
func (t *cff2Table) convertPrivate(b []byte) ([]dictEntry, error) {
	entries, err := parseCFF2Dict(b, t.blendScalars)
	if err != nil {
		return nil, err
	}
	var out []dictEntry
	for _, e := range entries {
		// Widths are written in the charstrings against a nominal width
		// of 0: defaultWidthX and nominalWidthX, not valid in CFF2, go.
		if e.op == cffOpSubrs || e.op == cff2OpVsindex || e.op == 20 || e.op == 21 {
			continue
		}
		operands := e.raw
		if e.deltas != nil {
			operands = nil
			var def, delta, prev float64
			for k := range e.args {
				d, sum := e.args[k]-e.deltas[k], e.deltas[k]
				if !deltaPrivateOps[e.op] {
					def, delta = 0, 0
				}
				def, delta = def+d, delta+sum
				rounded := delta
				if !unroundPrivateOps[e.op] {
					rounded = otRound(delta)
				}
				v := def + rounded
				operands = appendDictNumber(operands, v-prev)
				if deltaPrivateOps[e.op] {
					prev = v
				}
			}
		}
		out = append(out, dictEntry{op: e.op, operands: append([]byte(nil), operands...)})
	}
	return out, nil
}

// cff2Converter runs one CFF2 charstring and writes the CFF charstring of
// the same glyph.
type cff2Converter struct {
	t       *cff2Table
	local   [][]byte
	scalars []float64
	stack   []float64
	stems   int
	ops     int

	x, y   float64 // current point
	px, py int     // current point as written, rounded
	out    []byte
	// pending holds the arguments of the last path operator written, so
	// that consecutive segments of the same kind share it.
	pendingOp byte
	pending   []int
	lastLine  byte // 'h', 'v' or 'r': the kind of the last line queued
	ended     bool
}

func (t *cff2Table) convertCharString(g int) (_ []byte, err error) {
	if t.ops > maxFlattenedOps {
		return nil, fmt.Errorf("more than %d operations", maxFlattenedOps)
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("charstring: %v", r)
		}
	}()
	fd := t.fds[t.fdSelect[g]]
	c := &cff2Converter{t: t, local: fd.local}
	scalars, ok := t.blendScalars(fd.vsindex)
	if !ok {
		return nil, errors.New("bad vsindex")
	}
	c.scalars = scalars
	defer func() { t.ops += c.ops }()
	if err := c.run(t.charStrings[g], 0); err != nil {
		return nil, err
	}
	c.flush()
	c.out = append(c.out, 14)
	if len(c.out) > maxCharStringSize {
		return nil, errors.New("charstring too long")
	}
	return c.out, nil
}

func (c *cff2Converter) run(cs []byte, depth int) error {
	if depth > maxSubrDepth {
		return errors.New("subroutines nested too deep")
	}
	for i := 0; i < len(cs) && !c.ended; {
		if c.ops++; c.ops > maxCharStringOps {
			return errors.New("too many operations")
		}
		b0 := cs[i]
		if b0 >= 32 || b0 == 28 {
			var v float64
			switch {
			case b0 == 28:
				if i+3 > len(cs) {
					return errors.New("truncated number")
				}
				v = float64(int16(binary.BigEndian.Uint16(cs[i+1:])))
				i += 3
			case b0 <= 246:
				v = float64(int(b0) - 139)
				i++
			case b0 <= 254:
				if i+2 > len(cs) {
					return errors.New("truncated number")
				}
				w := (int(b0)-247)*256 + int(cs[i+1]) + 108
				if b0 >= 251 {
					w = -(int(b0)-251)*256 - int(cs[i+1]) - 108
				}
				v = float64(w)
				i += 2
			default:
				if i+5 > len(cs) {
					return errors.New("truncated number")
				}
				v = fixed1616(cs[i+1:])
				i += 5
			}
			if len(c.stack) >= maxCFF2Stack {
				return errors.New("stack overflow")
			}
			c.stack = append(c.stack, v)
			continue
		}
		i++
		op := int(b0)
		if b0 == 12 {
			if i >= len(cs) {
				return errors.New("truncated operator")
			}
			op = 1200 + int(cs[i])
			i++
		}
		switch op {
		case 10, 29: // callsubr, callgsubr
			if len(c.stack) < 1 {
				return errors.New("stack underflow")
			}
			subrs := c.local
			if op == 29 {
				subrs = c.t.global
			}
			k := int(c.stack[len(c.stack)-1]) + subrsBias(len(subrs))
			c.stack = c.stack[:len(c.stack)-1]
			if k < 0 || k >= len(subrs) {
				return errors.New("subroutine out of range")
			}
			if err := c.run(subrs[k], depth+1); err != nil {
				return err
			}
		case 11: // return, not in CFF2 but harmless
			return nil
		case 14: // endchar, not in CFF2 but harmless
			c.ended = true
		case 15: // vsindex
			if len(c.stack) != 1 {
				return errors.New("bad vsindex")
			}
			scalars, ok := c.t.blendScalars(int(c.stack[0]))
			if !ok {
				return errors.New("bad vsindex")
			}
			c.scalars, c.stack = scalars, c.stack[:0]
		case 16: // blend
			if len(c.stack) < 1 {
				return errors.New("stack underflow")
			}
			var err error
			if c.stack, err = applyBlend(c.stack, c.scalars); err != nil {
				return err
			}
		case 19, 20: // hintmask, cntrmask
			if len(c.stack) > 0 {
				if err := c.stem(23); err != nil {
					return err
				}
			}
			n := (c.stems + 7) / 8
			if i+n > len(cs) {
				return errors.New("truncated hint mask")
			}
			c.flush()
			c.out = append(c.out, b0)
			c.out = append(c.out, cs[i:i+n]...)
			i += n
		case 1, 3, 18, 23:
			if err := c.stem(byte(op)); err != nil {
				return err
			}
		default:
			if err := c.path(op); err != nil {
				return err
			}
			c.stack = c.stack[:0]
		}
	}
	return nil
}

// stem writes the stem hints on the stack: edges are made absolute,
// rounded and made relative again. More stems than a CFF operator takes are
// split into several operators, each relative to zero again.
func (c *cff2Converter) stem(op byte) error {
	if len(c.stack)%2 != 0 {
		return errors.New("bad stem hints")
	}
	c.flush()
	edge, written := 0.0, 0
	for k, v := range c.stack {
		if k > 0 && k%maxStack == 0 {
			c.out = append(c.out, op)
			written = 0
		}
		edge += v
		r := int(otRound(edge))
		var err error
		if c.out, err = appendCharStringInt(c.out, r-written); err != nil {
			return err
		}
		written = r
	}
	c.stems += len(c.stack) / 2
	c.stack = c.stack[:0]
	c.out = append(c.out, op)
	return nil
}

// path runs a path operator.
func (c *cff2Converter) path(op int) error {
	s := c.stack
	need := func(ok bool) error {
		if !ok {
			return fmt.Errorf("operator %d: bad arguments", op)
		}
		return nil
	}
	switch op {
	case 21: // rmoveto
		if err := need(len(s) == 2); err != nil {
			return err
		}
		c.moveTo(c.x+s[0], c.y+s[1])
	case 22: // hmoveto
		if err := need(len(s) == 1); err != nil {
			return err
		}
		c.moveTo(c.x+s[0], c.y)
	case 4: // vmoveto
		if err := need(len(s) == 1); err != nil {
			return err
		}
		c.moveTo(c.x, c.y+s[0])
	case 5: // rlineto
		if err := need(len(s) >= 2 && len(s)%2 == 0); err != nil {
			return err
		}
		for j := 0; j < len(s); j += 2 {
			c.lineTo(c.x+s[j], c.y+s[j+1])
		}
	case 6, 7: // hlineto, vlineto
		if err := need(len(s) >= 1); err != nil {
			return err
		}
		horizontal := op == 6
		for _, v := range s {
			if horizontal {
				c.lineTo(c.x+v, c.y)
			} else {
				c.lineTo(c.x, c.y+v)
			}
			horizontal = !horizontal
		}
	case 8: // rrcurveto
		if err := need(len(s) >= 6 && len(s)%6 == 0); err != nil {
			return err
		}
		for j := 0; j < len(s); j += 6 {
			c.curve(s[j], s[j+1], s[j+2], s[j+3], s[j+4], s[j+5])
		}
	case 24: // rcurveline
		if err := need(len(s) >= 8 && (len(s)-2)%6 == 0); err != nil {
			return err
		}
		j := 0
		for ; j+6 <= len(s)-2; j += 6 {
			c.curve(s[j], s[j+1], s[j+2], s[j+3], s[j+4], s[j+5])
		}
		c.lineTo(c.x+s[j], c.y+s[j+1])
	case 25: // rlinecurve
		if err := need(len(s) >= 8 && (len(s)-6)%2 == 0); err != nil {
			return err
		}
		j := 0
		for ; j+2 <= len(s)-6; j += 2 {
			c.lineTo(c.x+s[j], c.y+s[j+1])
		}
		c.curve(s[j], s[j+1], s[j+2], s[j+3], s[j+4], s[j+5])
	case 26: // vvcurveto: dx1? {dya dxb dyb dyc}+
		if err := need(len(s) >= 4 && len(s)%4 <= 1); err != nil {
			return err
		}
		dx1 := 0.0
		if len(s)%4 == 1 {
			dx1, s = s[0], s[1:]
		}
		for j := 0; j < len(s); j += 4 {
			c.curve(dx1, s[j], s[j+1], s[j+2], 0, s[j+3])
			dx1 = 0
		}
	case 27: // hhcurveto: dy1? {dxa dxb dyb dxc}+
		if err := need(len(s) >= 4 && len(s)%4 <= 1); err != nil {
			return err
		}
		dy1 := 0.0
		if len(s)%4 == 1 {
			dy1, s = s[0], s[1:]
		}
		for j := 0; j < len(s); j += 4 {
			c.curve(s[j], dy1, s[j+1], s[j+2], s[j+3], 0)
			dy1 = 0
		}
	case 30, 31: // vhcurveto, hvcurveto
		if err := need(len(s) >= 4 && (len(s)%4 == 0 || len(s)%4 == 1)); err != nil {
			return err
		}
		horizontal := op == 31
		for j := 0; j+4 <= len(s); j += 4 {
			last := 0.0
			if j+5 == len(s) {
				last = s[j+4]
			}
			if horizontal {
				c.curve(s[j], 0, s[j+1], s[j+2], last, s[j+3])
			} else {
				c.curve(0, s[j], s[j+1], s[j+2], s[j+3], last)
			}
			horizontal = !horizontal
		}
	case 1235: // flex
		if err := need(len(s) == 13); err != nil {
			return err
		}
		c.curve(s[0], s[1], s[2], s[3], s[4], s[5])
		c.curve(s[6], s[7], s[8], s[9], s[10], s[11])
	case 1234: // hflex
		if err := need(len(s) == 7); err != nil {
			return err
		}
		c.curve(s[0], 0, s[1], s[2], s[3], 0)
		c.curve(s[4], 0, s[5], -s[2], s[6], 0)
	case 1236: // hflex1
		if err := need(len(s) == 9); err != nil {
			return err
		}
		c.curve(s[0], s[1], s[2], s[3], s[4], 0)
		c.curve(s[5], 0, s[6], s[7], s[8], -(s[1] + s[3] + s[7]))
	case 1237: // flex1
		if err := need(len(s) == 11); err != nil {
			return err
		}
		dx, dy := s[0]+s[2]+s[4]+s[6]+s[8], s[1]+s[3]+s[5]+s[7]+s[9]
		c.curve(s[0], s[1], s[2], s[3], s[4], s[5])
		if math.Abs(dx) > math.Abs(dy) {
			c.curve(s[6], s[7], s[8], s[9], s[10], -dy)
		} else {
			c.curve(s[6], s[7], s[8], s[9], -dx, s[10])
		}
	default:
		return fmt.Errorf("operator %d not allowed", op)
	}
	return nil
}

func (c *cff2Converter) round(x, y float64) (int, int) {
	return int(otRound(x)), int(otRound(y))
}

// Segments are written as fontTools writes the charstrings of
// an instance: after rounding, consecutive moves are combined, empty lines
// and curves that are lines are dropped or made lines, and consecutive
// horizontal or vertical lines are merged.

func (c *cff2Converter) moveTo(x, y float64) {
	rx, ry := c.round(x, y)
	if c.pendingOp == 21 {
		c.pending[0] += rx - c.px
		c.pending[1] += ry - c.py
	} else {
		c.flush()
		c.pendingOp, c.pending = 21, append(c.pending, rx-c.px, ry-c.py)
	}
	c.x, c.y, c.px, c.py = x, y, rx, ry
}

func (c *cff2Converter) lineTo(x, y float64) {
	rx, ry := c.round(x, y)
	c.line(rx-c.px, ry-c.py)
	c.x, c.y, c.px, c.py = x, y, rx, ry
}

// line queues a line by its rounded vector.
func (c *cff2Converter) line(dx, dy int) {
	kind := byte('r')
	switch {
	case dx == 0 && dy == 0:
		return
	case dy == 0:
		kind = 'h'
	case dx == 0:
		kind = 'v'
	}
	if kind != 'r' && c.pendingOp == 5 && c.lastLine == kind {
		n := len(c.pending)
		c.pending[n-2] += dx
		c.pending[n-1] += dy
		return
	}
	c.add(5, dx, dy)
	c.lastLine = kind
}

// curve adds a curve given by relative control points, from the current
// point.
func (c *cff2Converter) curve(dxa, dya, dxb, dyb, dxc, dyc float64) {
	x1, y1 := c.x+dxa, c.y+dya
	x2, y2 := x1+dxb, y1+dyb
	x3, y3 := x2+dxc, y2+dyc
	r1x, r1y := c.round(x1, y1)
	r2x, r2y := c.round(x2, y2)
	r3x, r3y := c.round(x3, y3)
	if r1x == c.px && r1y == c.py && r3x == r2x && r3y == r2y {
		c.line(r2x-r1x, r2y-r1y)
	} else {
		c.add(8, r1x-c.px, r1y-c.py, r2x-r1x, r2y-r1y, r3x-r2x, r3y-r2y)
	}
	c.x, c.y, c.px, c.py = x3, y3, r3x, r3y
}

// add queues the arguments of a segment, written with the next segments of
// the same kind up to the operand limit.
func (c *cff2Converter) add(op byte, args ...int) {
	if c.pendingOp != op || len(c.pending)+len(args) > maxStack {
		c.flush()
	}
	c.pendingOp = op
	c.pending = append(c.pending, args...)
}

// flush writes the queued segments. Coordinates outside the range of a
// charstring number are clamped, which only a malformed font produces.
func (c *cff2Converter) flush() {
	if len(c.pending) == 0 {
		return
	}
	for _, v := range c.pending {
		c.out, _ = appendCharStringInt(c.out, min(max(v, math.MinInt16), math.MaxInt16))
	}
	c.out = append(c.out, c.pendingOp)
	c.pending, c.pendingOp = c.pending[:0], 0
}

// appendCharStringInt appends an integer charstring operand.
func appendCharStringInt(dst []byte, v int) ([]byte, error) {
	switch {
	case v >= -107 && v <= 107:
		return append(dst, byte(v+139)), nil
	case v >= 108 && v <= 1131:
		v -= 108
		return append(dst, byte(v>>8+247), byte(v)), nil
	case v >= -1131 && v <= -108:
		v = -v - 108
		return append(dst, byte(v>>8+251), byte(v)), nil
	case v >= math.MinInt16 && v <= math.MaxInt16:
		return binary.BigEndian.AppendUint16(append(dst, 28), uint16(int16(v))), nil
	}
	return dst, errors.New("number out of range")
}
