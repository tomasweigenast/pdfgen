package subset

import (
	"encoding/binary"
	"errors"
	"math"
	"strconv"
)

// errUnterminatedReal reports a real number operand of a CFF DICT that runs
// to the end of the DICT without the 0xf nibble that ends it (Adobe
// Technical Note #5176, section 4 and Table 5).
var errUnterminatedReal = errors.New("CFF DICT: unterminated real number")

// checkCFFRealNumbers looks for unterminated real numbers in the DICTs of a
// CFF table that the font parser reads: the Top DICT, the Font DICTs of the
// FDArray and the Private DICTs. The parser does not stop at the end of a
// DICT while it reads a real number: past the end it reads zeros, which it
// takes for digits, and grows the number without bound. The DICTs are found
// the way that parser finds them, which is more lenient than [cffIndex] and
// [parseDict], so that no DICT it reads is left out.
func checkCFFRealNumbers(b []byte) error {
	// The header is four bytes, then the Name and Top DICT INDEXes.
	if len(b) < 4 {
		return nil
	}
	_, off, ok := lenientIndex(b, 4)
	if !ok {
		return nil
	}
	tops, _, ok := lenientIndex(b, off)
	if !ok || len(tops) == 0 {
		return nil
	}
	top, err := scanDict(tops[0])
	if err != nil {
		return err
	}
	// The Font DICTs of the FDArray, then the Private DICTs that the Top
	// DICT and the Font DICTs point to.
	dicts := [][]scannedOp{top}
	for _, op := range top {
		if op.op != 256+36 || len(op.args) != 1 {
			continue
		}
		fds, _, ok := lenientIndex(b, op.args[0])
		if !ok {
			continue
		}
		for _, fd := range fds {
			ops, err := scanDict(fd)
			if err != nil {
				return err
			}
			dicts = append(dicts, ops)
		}
	}
	for _, ops := range dicts {
		for _, op := range ops {
			if op.op != 18 || len(op.args) != 2 {
				continue
			}
			size, at := op.args[0], op.args[1]
			if at < 0 || size < 0 || at > len(b) || size > len(b)-at {
				continue
			}
			if _, err := scanDict(b[at : at+size]); err != nil {
				return err
			}
		}
	}
	return nil
}

type scannedOp struct {
	op   int
	args []int
}

// cffDictOperands is the number of operands that each DICT operator takes,
// -1 for all those on the stack; the others take one. Operands an operator
// does not take stay on the stack for the next one.
var cffDictOperands = map[int]int{
	256 + 7: 6, 5: 4, 14: -1, 18: 2, 256 + 23: -1, 256 + 30: 3,
	6: -1, 7: -1, 8: -1, 9: -1, 256 + 12: -1, 256 + 13: -1,
}

// scanDict returns the operators of a DICT with their integer operands, as
// the font parser reads them, or errUnterminatedReal.
func scanDict(b []byte) ([]scannedOp, error) {
	var ops []scannedOp
	var stack []int
	for i := 0; i < len(b); {
		b0 := int(b[i])
		i++
		switch {
		case b0 < 22:
			if b0 == 12 {
				if i < len(b) {
					b0 = 256 + int(b[i])
				} else {
					b0 = 256
				}
				i++
			}
			n, ok := cffDictOperands[b0]
			if !ok {
				n = 1
			} else if n == -1 {
				n = len(stack)
			}
			if n > len(stack) {
				return ops, nil // the parser stops here
			}
			ops = append(ops, scannedOp{op: b0, args: stack[len(stack)-n:]})
			stack = stack[: len(stack)-n : len(stack)-n]
		case b0 >= 22 && b0 < 28 || b0 == 31 || b0 == 255:
			// reserved, skipped
		case b0 == 28:
			v := 0
			if i+2 <= len(b) {
				v = int(int16(binary.BigEndian.Uint16(b[i:])))
			}
			stack = append(stack, v)
			i += 2
		case b0 == 29:
			v := 0
			if i+4 <= len(b) {
				v = int(int32(binary.BigEndian.Uint32(b[i:])))
			}
			stack = append(stack, v)
			i += 4
		case b0 == 30:
			v, n, err := realNumber(b[i:])
			if err != nil {
				return nil, err
			}
			stack = append(stack, v)
			i += n
		case b0 <= 246:
			stack = append(stack, b0-139)
		case b0 <= 250:
			v := (b0 - 247) * 256
			if i < len(b) {
				v += int(b[i])
			}
			stack = append(stack, v+108)
			i++
		default:
			v := -(b0 - 251) * 256
			if i < len(b) {
				v -= int(b[i])
			}
			stack = append(stack, v-108)
			i++
		}
	}
	return ops, nil
}

// realNumber reads the nibbles of a real number operand and returns its
// value rounded to an integer and the bytes it takes.
func realNumber(b []byte) (int, int, error) {
	var num []byte
	for i, c := range b {
		for _, nib := range []byte{c >> 4, c & 0x0F} {
			switch nib {
			case 0x0A:
				num = append(num, '.')
			case 0x0B:
				num = append(num, 'E')
			case 0x0C:
				num = append(num, 'E', '-')
			case 0x0D:
			case 0x0E:
				num = append(num, '-')
			case 0x0F:
				f, err := strconv.ParseFloat(string(num), 32)
				if err != nil || math.IsInf(f, 0) || math.Abs(f) > math.MaxInt32 {
					return 0, i + 1, nil
				}
				return int(math.Round(f)), i + 1, nil
			default:
				num = append(num, '0'+nib)
			}
		}
	}
	return 0, len(b), errUnterminatedReal
}

// lenientIndex reads the INDEX at off as the font parser does: the offsets
// need not grow, and items whose offsets are out of order are left out, as
// the parser cannot read them either.
func lenientIndex(b []byte, off int) ([][]byte, int, bool) {
	if off < 0 || off+2 > len(b) {
		return nil, 0, false
	}
	count := int(binary.BigEndian.Uint16(b[off:]))
	if count == 0 {
		return nil, off + 2, true
	}
	if off+3 > len(b) {
		return nil, 0, false
	}
	offSize := int(b[off+2])
	start := off + 3
	if offSize < 1 || offSize > 4 || len(b)-start < offSize*(count+1) {
		return nil, 0, false
	}
	offsets := make([]int, count+1)
	for i := range offsets {
		v := 0
		for _, c := range b[start+i*offSize : start+(i+1)*offSize] {
			v = v<<8 | int(c)
		}
		offsets[i] = v - 1
	}
	data := start + offSize*(count+1)
	end := offsets[count]
	if end < 0 || end > len(b)-data {
		return nil, 0, false
	}
	items := make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		lo, hi := offsets[i], offsets[i+1]
		if lo >= 0 && lo <= hi && hi <= end {
			items = append(items, b[data+lo:data+hi])
		}
	}
	return items, data + end, true
}
