package subset

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Charstrings are flattened (Adobe Technical Note 5177): subroutine calls
// are replaced by the code they run, so that the subset needs no
// subroutines, and hints can then be dropped glyph by glyph.

const (
	// maxSubrDepth is the subroutine nesting limit of Type 2 charstrings.
	maxSubrDepth = 10
	// maxCharStringOps bounds the numbers and operators run for one glyph,
	// maxCharStringSize the length of its flattened charstring and
	// maxFlattenedSize the length of all the flattened charstrings of a
	// subset, so that subroutines called many times cannot make a small
	// font expand without limit.
	maxCharStringOps  = 65535
	maxCharStringSize = 65535
	maxFlattenedSize  = 16 << 20
	// maxFlattenedOps bounds the operations run for all the glyphs of a
	// subset, and maxStack the operands of one operator (the Type 2 limit).
	maxFlattenedOps = 1 << 24
	maxStack        = 48
)

// ErrCharStrings is wrapped by the errors for CFF charstrings that cannot be
// flattened: malformed, using arithmetic operators, or beyond the limits
// above. Such fonts can still be subset with [Options.KeepCharStrings].
var ErrCharStrings = fmt.Errorf("%w: charstrings that cannot be flattened", ErrUnsupported)

var errCharString = ErrCharStrings

// cffSubrs holds the subroutines the charstrings of a name-keyed CFF table
// call.
type cffSubrs struct {
	global, local [][]byte
}

func subrsBias(n int) int {
	switch {
	case n < 1240:
		return 107
	case n < 33900:
		return 1131
	}
	return 32768
}

// readCFFSubrs returns the global and local subroutines of a CFF table, and
// the layout of the table.
func readCFFSubrs(table []byte) (*cffLayout, cffSubrs, error) {
	l, err := parseCFFLayout(table)
	if err != nil {
		return nil, cffSubrs{}, err
	}
	var s cffSubrs
	if s.global, _, err = cffIndex(table, l.stringsEnd); err != nil {
		return nil, cffSubrs{}, err
	}
	private, err := l.privateDict(table)
	if err != nil {
		return nil, cffSubrs{}, err
	}
	for _, e := range private {
		if e.op == cffOpSubrs && len(e.values) == 1 {
			if s.local, _, err = cffIndex(table, l.private+e.values[0]); err != nil {
				return nil, cffSubrs{}, fmt.Errorf("local subroutines: %w", err)
			}
		}
	}
	return l, s, nil
}

// flattener rewrites one charstring.
type flattener struct {
	subrs   cffSubrs
	hinting bool
	out     []byte
	ops     int
	// pending holds the numbers pushed since the last operator.
	pending []operand
	stems   int
	// cleared is set by the first operator that clears the stack, after
	// which no operand can be the advance width.
	cleared bool
	done    bool
}

// operand is a number of a charstring, as encoded, with its integer value.
type operand struct {
	encoded []byte
	value   int
}

// flattenCharString returns cs with its subroutine calls expanded and, without
// hinting, its hints dropped.
func flattenCharString(cs []byte, subrs cffSubrs, hinting bool) ([]byte, error) {
	out, _, err := flattenCounting(cs, subrs, hinting)
	return out, err
}

// flattenCounting is flattenCharString that also returns the number of
// operations run.
func flattenCounting(cs []byte, subrs cffSubrs, hinting bool) ([]byte, int, error) {
	f := &flattener{subrs: subrs, hinting: hinting}
	if err := f.run(cs, 0); err != nil {
		return nil, 0, err
	}
	if !f.done {
		return nil, 0, fmt.Errorf("%w: no endchar", errCharString)
	}
	return f.out, f.ops, nil
}

func (f *flattener) emit(b ...byte) error {
	if len(f.out)+len(b) > maxCharStringSize {
		return fmt.Errorf("%w: flattened charstring longer than %d bytes", errCharString, maxCharStringSize)
	}
	f.out = append(f.out, b...)
	return nil
}

// flush writes the pending operands or, with widthOnly, only the advance
// width if they start with one.
func (f *flattener) flush(widthOnly bool, args int) error {
	pending := f.pending
	f.pending = f.pending[:0]
	if widthOnly {
		if f.cleared || args%2 == 0 || len(pending) == 0 {
			return nil
		}
		pending = pending[:1]
	}
	for _, p := range pending {
		if err := f.emit(p.encoded...); err != nil {
			return err
		}
	}
	return nil
}

func (f *flattener) run(cs []byte, depth int) error {
	for i := 0; i < len(cs) && !f.done; {
		if f.ops++; f.ops > maxCharStringOps {
			return fmt.Errorf("%w: more than %d operations", errCharString, maxCharStringOps)
		}
		b0 := int(cs[i])
		if n, v, ok := charStringNumber(cs[i:]); ok {
			if len(f.pending) == maxStack {
				return fmt.Errorf("%w: more than %d operands", errCharString, maxStack)
			}
			f.pending = append(f.pending, operand{cs[i : i+n], v})
			i += n
			continue
		} else if n > 0 {
			return fmt.Errorf("%w: truncated number", errCharString)
		}
		i++
		args := len(f.pending)
		switch b0 {
		case 10, 29: // callsubr, callgsubr
			if args == 0 {
				return fmt.Errorf("%w: subroutine call without an index", errCharString)
			}
			if depth >= maxSubrDepth {
				return fmt.Errorf("%w: subroutines nested deeper than %d", errCharString, maxSubrDepth)
			}
			subrs := f.subrs.local
			if b0 == 29 {
				subrs = f.subrs.global
			}
			index := f.pending[args-1].value + subrsBias(len(subrs))
			if index < 0 || index >= len(subrs) {
				return fmt.Errorf("%w: subroutine %d out of range", errCharString, index)
			}
			f.pending = f.pending[:args-1]
			if err := f.run(subrs[index], depth+1); err != nil {
				return err
			}
		case 11: // return
			if depth == 0 {
				return fmt.Errorf("%w: return outside a subroutine", errCharString)
			}
			return nil
		case 1, 3, 18, 23: // hstem, vstem, hstemhm, vstemhm
			f.stems += args / 2
			if err := f.operator(!f.hinting, args, byte(b0)); err != nil {
				return err
			}
		case 19, 20: // hintmask, cntrmask
			f.stems += args / 2
			n := (f.stems + 7) / 8
			if i+n > len(cs) {
				return fmt.Errorf("%w: truncated mask", errCharString)
			}
			if err := f.operator(!f.hinting, args, byte(b0)); err != nil {
				return err
			}
			if f.hinting {
				if err := f.emit(cs[i : i+n]...); err != nil {
					return err
				}
			}
			i += n
		case 12:
			if i >= len(cs) {
				return fmt.Errorf("%w: truncated operator", errCharString)
			}
			b1 := int(cs[i])
			i++
			switch {
			case b1 == 0: // dotsection, a deprecated hint
				if err := f.operator(!f.hinting, args, 12, 0); err != nil {
					return err
				}
			case b1 >= 34 && b1 <= 37: // flex operators
				if err := f.operator(false, args, 12, byte(b1)); err != nil {
					return err
				}
			default:
				// Arithmetic and storage operators compute operands the
				// flattener cannot follow.
				return fmt.Errorf("%w: operator 12 %d", errCharString, b1)
			}
		case 14: // endchar
			if err := f.operator(false, args, 14); err != nil {
				return err
			}
			f.done = true
		case 4, 5, 6, 7, 8, 21, 22, 24, 25, 26, 27, 30, 31:
			if err := f.operator(false, args, byte(b0)); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: reserved operator %d", errCharString, b0)
		}
	}
	return nil
}

// operator writes an operator with its pending operands, or drops it with
// them but the advance width.
func (f *flattener) operator(drop bool, args int, op ...byte) error {
	if err := f.flush(drop, args); err != nil {
		return err
	}
	f.cleared = true
	if drop {
		return nil
	}
	return f.emit(op...)
}

// charStringNumber decodes the number at the start of b: its length, and its
// integer value. A length without ok means a truncated number.
func charStringNumber(b []byte) (n, v int, ok bool) {
	b0 := int(b[0])
	switch {
	case b0 == 28:
		if len(b) < 3 {
			return 3, 0, false
		}
		return 3, int(int16(binary.BigEndian.Uint16(b[1:]))), true
	case b0 >= 32 && b0 <= 246:
		return 1, b0 - 139, true
	case b0 >= 247 && b0 <= 250:
		if len(b) < 2 {
			return 2, 0, false
		}
		return 2, (b0-247)*256 + int(b[1]) + 108, true
	case b0 >= 251 && b0 <= 254:
		if len(b) < 2 {
			return 2, 0, false
		}
		return 2, -(b0-251)*256 - int(b[1]) - 108, true
	case b0 == 255:
		if len(b) < 5 {
			return 5, 0, false
		}
		return 5, int(int32(binary.BigEndian.Uint32(b[1:])) >> 16), true
	}
	return 0, 0, false
}

// flattenCFF returns the charstrings of the glyphs of a CFF table flattened.
func flattenCFF(table []byte, glyphs []uint16, hinting bool) ([][]byte, error) {
	l, subrs, err := readCFFSubrs(table)
	if err != nil {
		return nil, err
	}
	out := make([][]byte, len(glyphs))
	var budget flattenBudget
	for i, g := range glyphs {
		if int(g) >= len(l.items) {
			return nil, errors.New("glyph outside the CharStrings INDEX")
		}
		if out[i], err = budget.flatten(l.items[g], subrs, hinting); err != nil {
			return nil, fmt.Errorf("glyph %d: %w", g, err)
		}
	}
	return out, nil
}

// flattenBudget bounds the work and the output of flattening the glyphs of
// one subset.
type flattenBudget struct {
	size, ops int
}

// flatten is flattenCharString within the limits of the whole subset.
func (b *flattenBudget) flatten(cs []byte, subrs cffSubrs, hinting bool) ([]byte, error) {
	out, ops, err := flattenCounting(cs, subrs, hinting)
	if err != nil {
		return nil, err
	}
	if b.ops += ops; b.ops > maxFlattenedOps {
		return nil, fmt.Errorf("%w: more than %d operations", errCharString, maxFlattenedOps)
	}
	if b.size += len(out); b.size > maxFlattenedSize {
		return nil, fmt.Errorf("%w: flattened charstrings longer than %d bytes", errCharString, maxFlattenedSize)
	}
	return out, nil
}

// rewriteCFF returns a CFF table with the given charstrings, one per glyph,
// and without subroutines. The table is rebuilt from its header, Name
// INDEX, Top DICT, String INDEX, charset, encoding and Private DICT, so
// that no unused data stays in it.
func rewriteCFF(table []byte, charStrings [][]byte) ([]byte, error) {
	l, err := parseCFFLayout(table)
	if err != nil {
		return nil, err
	}
	if len(charStrings) != len(l.items) {
		return nil, errors.New("charstring count mismatch")
	}
	var charset, encoding []byte
	encodingOffset := -1
	if l.charset >= 0 {
		if charset, err = cffCharset(table, l.charset, len(l.items)); err != nil {
			return nil, err
		}
	}
	for _, e := range l.top {
		if e.op == cffOpEncoding && len(e.values) == 1 && e.values[0] > 1 {
			encodingOffset = e.values[0]
			if encoding, err = cffEncoding(table, encodingOffset); err != nil {
				return nil, err
			}
		}
	}
	var private []byte
	if l.private >= 0 {
		entries, err := l.privateDict(table)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.op == cffOpSubrs {
				continue
			}
			private = appendDictEntry(append(private, e.operands...), e.op)
		}
	}
	charStringsIndex := writeCFFIndex(charStrings)

	build := func(base int) []byte {
		at := base
		charsetAt := at
		at += len(charset)
		encodingAt := at
		at += len(encoding)
		charStringsAt := at
		at += len(charStringsIndex)
		privateAt := at
		var dict []byte
		for _, e := range l.top {
			operands := e.operands
			switch e.op {
			case cffOpCharset:
				if l.charset >= 0 {
					operands = fixedInt(nil, charsetAt)
				}
			case cffOpEncoding:
				if encodingOffset >= 0 {
					operands = fixedInt(nil, encodingAt)
				}
			case cffOpCharStrings:
				operands = fixedInt(nil, charStringsAt)
			case cffOpPrivate:
				operands = fixedInt(fixedInt(nil, len(private)), privateAt)
			}
			dict = appendDictEntry(append(dict, operands...), e.op)
		}
		return writeCFFIndex([][]byte{dict})
	}
	fixed := l.topStart + len(table[l.topEnd:l.stringsEnd]) + 2
	top := build(fixed + len(build(0)))

	out := append([]byte(nil), table[:l.topStart]...)
	out = append(out, top...)
	out = append(out, table[l.topEnd:l.stringsEnd]...)
	out = append(out, 0, 0) // no global subroutines
	out = append(out, charset...)
	out = append(out, encoding...)
	out = append(out, charStringsIndex...)
	out = append(out, private...)
	return out, nil
}

func appendDictEntry(dst []byte, op int) []byte {
	if op >= 1200 {
		return append(dst, 12, byte(op-1200))
	}
	return append(dst, byte(op))
}

// cffCharset returns the charset at off for a font of n glyphs.
func cffCharset(table []byte, off, n int) ([]byte, error) {
	errBad := errors.New("bad charset")
	if n < 1 || off >= len(table) {
		return nil, errBad
	}
	end := off + 1
	switch table[off] {
	case 0:
		end += 2 * (n - 1)
	case 1, 2:
		size := 3 + int(table[off]) - 1
		for covered := 0; covered < n-1; {
			if end+size > len(table) {
				return nil, errBad
			}
			left := int(table[end+2])
			if size == 4 {
				left = int(binary.BigEndian.Uint16(table[end+2:]))
			}
			covered += left + 1
			end += size
		}
	default:
		return nil, errBad
	}
	if end > len(table) {
		return nil, errBad
	}
	return table[off:end], nil
}

// cffEncoding returns the encoding at off.
func cffEncoding(table []byte, off int) ([]byte, error) {
	errBad := errors.New("bad encoding")
	if off+2 > len(table) {
		return nil, errBad
	}
	format, count := table[off], int(table[off+1])
	end := off + 2
	switch format & 0x7F {
	case 0:
		end += count
	case 1:
		end += 2 * count
	default:
		return nil, errBad
	}
	if format&0x80 != 0 {
		if end >= len(table) {
			return nil, errBad
		}
		end += 1 + 3*int(table[end])
	}
	if end > len(table) {
		return nil, errBad
	}
	return table[off:end], nil
}

// rewriteCFFSubset replaces the charstrings of the CFF table of a subset by
// the flattened charstrings of its glyphs, and drops its subroutines. Glyph 0
// entries keep the charstring of the subset, emptied or restored, which
// calls no subroutine. Without flattened charstrings, as for blank subsets,
// the charstrings of the subset are flattened.
func rewriteCFFSubset(tables map[string][]byte, flat [][]byte, glyphs []uint16, hinting bool) error {
	table := tables["CFF "]
	l, subrs, err := readCFFSubrs(table)
	if err != nil {
		return err
	}
	out := make([][]byte, len(l.items))
	for i, cs := range l.items {
		if flat != nil && i < len(glyphs) && glyphs[i] != 0 {
			out[i] = flat[i]
			continue
		}
		if out[i], err = flattenCharString(cs, subrs, hinting); err != nil {
			return fmt.Errorf("glyph %d: %w", i, err)
		}
	}
	if tables["CFF "], err = rewriteCFF(table, out); err != nil {
		return err
	}
	return nil
}
