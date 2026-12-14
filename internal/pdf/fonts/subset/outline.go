package subset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// SegmentOp is the operation of a Segment.
type SegmentOp uint8

// Segment operations.
const (
	MoveTo SegmentOp = iota // to Args[0]
	LineTo                  // to Args[0]
	QuadTo                  // through Args[0] to Args[1]
	CubeTo                  // through Args[0] and Args[1] to Args[2]
)

// Segment is a piece of a glyph outline: an operation and its points, in
// font units, with y going up.
type Segment struct {
	Op   SegmentOp
	Args [3][2]float32
}

// OutlineProgram returns an OpenType font program with CFF outlines for a
// font of len(outlines) glyphs: glyph i is drawn by outlines[i], without
// hints, has the advance advances[i] and CID i, so that a CIDFontType0 font
// selects it with code i. The cmap maps chars to glyphs. The head and hhea
// tables come from the face at index of data; nothing else of it is read,
// so the program can stand for a font whose outline table cannot be
// subset. A glyph whose outline cannot be written, past the size bound or
// with points out of range, is left empty.
func OutlineProgram(data []byte, index int, outlines [][]Segment, advances []uint16, chars map[rune]uint16) ([]byte, error) {
	n := len(outlines)
	if n == 0 || n > 0xFFFF {
		return nil, fmt.Errorf("%d glyphs in an outline program", n)
	}
	if len(advances) != n {
		return nil, fmt.Errorf("%d advances for %d glyphs", len(advances), n)
	}
	head, hhea, upem, err := outlineTables(data, index)
	if err != nil {
		return nil, err
	}

	charStrings := make([][]byte, n)
	size := 0
	for g, segs := range outlines {
		cs := outlineCharString(segs)
		if size+len(cs) > maxFlattenedSize {
			cs = []byte{14} // endchar
		}
		charStrings[g] = cs
		size += len(cs)
	}
	c := &cidCFF{
		size:        size,
		head:        append([]byte{1, 0, 4, 4}, writeCFFIndex([][]byte{[]byte("Outlines")})...),
		strings:     writeCFFIndex([][]byte{[]byte("Adobe"), []byte("Identity")}),
		charStrings: charStrings,
		fdSelect:    make([]byte, n),
		fds: []cidFontDict{{
			entries: []dictEntry{{op: cffOpPrivate, operands: fixedInt(fixedInt(nil, 0), 0)}},
			localAt: -1,
		}},
	}
	// ROS Adobe-Identity-0: the two strings are the first after the 391
	// standard ones.
	ros := appendDictNumber(appendDictNumber(appendDictNumber(nil, 391), 392), 0)
	c.top = []dictEntry{{op: cffOpROS, operands: ros}}
	if upem != 1000 {
		var m []byte
		for _, v := range []float64{1 / float64(upem), 0, 0, 1 / float64(upem), 0, 0} {
			m = appendDictNumber(m, v)
		}
		c.top = append(c.top, dictEntry{op: cffOpFontMatrix, operands: m})
	}
	for _, op := range []int{cffOpCharStrings, cffOpFDArray, cffOpFDSelect} {
		c.top = append(c.top, dictEntry{op: op, operands: fixedInt(nil, 0)})
	}
	glyphs := make([]uint16, n)
	for g := range glyphs {
		glyphs[g] = uint16(g)
	}
	cff, err := c.write(glyphs, Options{KeepCharStrings: true, KeepNotdef: true}, nil, n)
	if err != nil {
		return nil, fmt.Errorf("CFF: %w", err)
	}

	hhea = bytes.Clone(hhea[:36])
	binary.BigEndian.PutUint16(hhea[34:], uint16(n))
	hmtx := make([]byte, 0, 4*n)
	for _, adv := range advances {
		hmtx = binary.BigEndian.AppendUint16(hmtx, adv)
		hmtx = binary.BigEndian.AppendUint16(hmtx, 0)
	}
	maxp := binary.BigEndian.AppendUint16([]byte{0, 0, 0x50, 0}, uint16(n))
	return writeSFNT(tagOTTO, map[string][]byte{
		"CFF ": cff,
		"cmap": characterMap(chars),
		"head": head[:54],
		"hhea": hhea,
		"hmtx": hmtx,
		"maxp": maxp,
	}), nil
}

// CheckOutlineProgram returns the error OutlineProgram gives for any glyphs
// of the face at index of data: nil when it can write their program.
func CheckOutlineProgram(data []byte, index int) error {
	_, _, _, err := outlineTables(data, index)
	return err
}

// outlineTables returns the head and hhea tables of the face at index of
// data, which an outline program keeps, and its units per em.
func outlineTables(data []byte, index int) (head, hhea []byte, upem int, err error) {
	tables, _, err := readTables(data, index)
	if err != nil {
		return nil, nil, 0, err
	}
	head, hhea = tables["head"], tables["hhea"]
	if len(head) < 54 || len(hhea) < 36 {
		return nil, nil, 0, errors.New("missing or short head or hhea table")
	}
	upem = int(binary.BigEndian.Uint16(head[18:]))
	if upem < 16 || upem > 16384 {
		return nil, nil, 0, fmt.Errorf("unitsPerEm %d", upem)
	}
	return head, hhea, upem, nil
}

// outlineCharString returns a Type 2 charstring that draws segs, or an empty
// one, which only ends the glyph, when segs cannot be written: an unknown
// operation, a drawing operation before the first move, or a point that is
// not finite or out of the range of charstring numbers.
func outlineCharString(segs []Segment) []byte {
	const one = 1 << 16 // 16.16 fixed
	const most = math.MaxInt16 * one
	var cs []byte
	var x, y int64 // the current point, in 16.16 fixed
	point := func(p [2]float32) bool {
		var q [2]int64
		for i, v := range p {
			f := math.Round(float64(v) * one)
			if math.IsNaN(f) || math.Abs(f) > most {
				return false
			}
			q[i] = int64(f)
		}
		dx, dy := q[0]-x, q[1]-y
		if dx < -most || dx > most || dy < -most || dy > most {
			return false
		}
		cs = appendCharStringNumber(appendCharStringNumber(cs, dx), dy)
		x, y = q[0], q[1]
		return true
	}
	moved := false
	for _, s := range segs {
		var ok bool
		switch {
		case s.Op == MoveTo:
			ok, moved = point(s.Args[0]), true
			cs = append(cs, 21) // rmoveto
		case !moved:
			return []byte{14}
		case s.Op == LineTo:
			ok = point(s.Args[0])
			cs = append(cs, 5) // rlineto
		case s.Op == QuadTo:
			// The cubic through the two points two thirds of the way from
			// each end to the control point.
			x0, y0 := float32(x)/one, float32(y)/one
			q, e := s.Args[0], s.Args[1]
			ok = point([2]float32{x0 + 2*(q[0]-x0)/3, y0 + 2*(q[1]-y0)/3}) &&
				point([2]float32{e[0] + 2*(q[0]-e[0])/3, e[1] + 2*(q[1]-e[1])/3}) &&
				point(e)
			cs = append(cs, 8) // rrcurveto
		case s.Op == CubeTo:
			ok = point(s.Args[0]) && point(s.Args[1]) && point(s.Args[2])
			cs = append(cs, 8) // rrcurveto
		}
		if !ok {
			return []byte{14}
		}
	}
	return append(cs, 14) // endchar
}

// appendCharStringNumber appends v, in 16.16 fixed, as a charstring
// operand: an integer when it has no fraction, and a fixed number with
// operator 255 otherwise. v is within the range of 16.16 numbers.
func appendCharStringNumber(dst []byte, v int64) []byte {
	if v%(1<<16) != 0 {
		return binary.BigEndian.AppendUint32(append(dst, 255), uint32(int32(v)))
	}
	n := v >> 16
	switch {
	case n >= -107 && n <= 107:
		return append(dst, byte(n+139))
	case n >= 108 && n <= 1131:
		n -= 108
		return append(dst, byte(n>>8+247), byte(n))
	case n >= -1131 && n <= -108:
		n = -n - 108
		return append(dst, byte(n>>8+251), byte(n))
	}
	return binary.BigEndian.AppendUint16(append(dst, 28), uint16(int16(n)))
}
