package fonts

import (
	"bytes"
	"encoding/binary"
)

// Limits of the check of COLR tables done before the table is parsed. Paint
// subtables of version 1 are reached by offsets, and several paints may share
// one, so a parser that expands them as a tree does work exponential in the
// size of a hostile table. The limits are those of the HarfBuzz sanitizer,
// which rejects the whole table when they are exceeded.
const (
	// colrCheckMaxDepth is the deepest nesting of paints.
	colrCheckMaxDepth = 64
	// colrCheckOpsFactor, colrCheckMinOps and colrCheckMaxOps give the
	// operations budget of a table: its length times the factor, clamped
	// to the bounds. Arrays cost their length in bytes, and each visit of a
	// composite paint its size, shared paints counting once per visit.
	colrCheckOpsFactor = 64
	colrCheckMinOps    = 16384
	colrCheckMaxOps    = 0x3FFFFFFF
)

// colrSane reports whether the raw COLR table is within the limits above,
// and its arrays and paints within the table.
func colrSane(raw []byte) bool {
	c := colrChecker{data: raw, ops: min(max(int64(len(raw))*colrCheckOpsFactor, colrCheckMinOps), colrCheckMaxOps)}
	return c.table()
}

type colrChecker struct {
	data  []byte
	ops   int64
	depth int
}

// in reports whether n bytes from off are in the table.
func (c *colrChecker) in(off, n int64) bool {
	return off >= 0 && n >= 0 && off <= int64(len(c.data)) && int64(len(c.data))-off >= n
}

// array checks an array of n bytes at off and charges it to the budget.
func (c *colrChecker) array(off, n int64) bool {
	if !c.in(off, n) {
		return false
	}
	c.ops -= n
	return c.ops > 0
}

func (c *colrChecker) u8(off int64) int64  { return int64(c.data[off]) }
func (c *colrChecker) u16(off int64) int64 { return int64(binary.BigEndian.Uint16(c.data[off:])) }
func (c *colrChecker) u24(off int64) int64 {
	return int64(c.data[off])<<16 | int64(binary.BigEndian.Uint16(c.data[off+1:]))
}
func (c *colrChecker) u32(off int64) int64 { return int64(binary.BigEndian.Uint32(c.data[off:])) }

func (c *colrChecker) table() bool {
	if !c.in(0, 14) {
		return false
	}
	version := c.u16(0)
	if !c.array(c.u32(4), 6*c.u16(2)) || !c.array(c.u32(8), 4*c.u16(12)) {
		return false
	}
	if version == 0 {
		return true
	}
	if !c.in(0, 34) {
		return false
	}
	if base := c.u32(14); base != 0 {
		if !c.in(base, 4) {
			return false
		}
		n := c.u32(base)
		if !c.array(base+4, 6*n) {
			return false
		}
		for i := range n {
			if !c.paintAt(base, c.u32(base+4+6*i+2)) {
				return false
			}
		}
	}
	if list := c.u32(18); list != 0 {
		if !c.in(list, 4) {
			return false
		}
		n := c.u32(list)
		if !c.array(list+4, 4*n) {
			return false
		}
		for i := range n {
			if !c.paintAt(list, c.u32(list+4+4*i)) {
				return false
			}
		}
	}
	return true
}

// paintSizes are the sizes of the paint formats, by format.
var paintSizes = [...]int64{
	1: 6, 2: 5, 3: 9, 4: 16, 5: 20, 6: 16, 7: 20, 8: 12, 9: 16, 10: 6, 11: 3,
	12: 7, 13: 7, 14: 8, 15: 12, 16: 8, 17: 12, 18: 12, 19: 16, 20: 6, 21: 10,
	22: 10, 23: 14, 24: 6, 25: 10, 26: 10, 27: 14, 28: 8, 29: 12, 30: 12,
	31: 16, 32: 8,
}

// paintAt checks the paint at offset off from base, where a null offset
// stands for no paint.
func (c *colrChecker) paintAt(base, off int64) bool {
	if off == 0 {
		return true
	}
	return c.paint(base + off)
}

func (c *colrChecker) paint(p int64) bool {
	if c.depth >= colrCheckMaxDepth || !c.in(p, 1) {
		return false
	}
	c.depth++
	defer func() { c.depth-- }()
	format := c.u8(p)
	if format == 0 || format >= int64(len(paintSizes)) {
		// Unknown formats are skipped by painters.
		return true
	}
	if !c.in(p, paintSizes[format]) {
		return false
	}
	switch {
	case format >= 4 && format <= 9:
		stop := int64(6)
		if format%2 == 1 {
			stop = 10
		}
		line := p + c.u24(p+1)
		return c.u24(p+1) == 0 || (c.in(line, 3) && c.array(line+3, stop*c.u16(line+1)))
	case format == 10:
		return c.paintAt(p, c.u24(p+1))
	case format == 12 || format == 13:
		size := int64(24)
		if format == 13 {
			size = 28
		}
		if t := c.u24(p + 4); t != 0 && !c.in(p+t, size) {
			return false
		}
		return c.paintAt(p, c.u24(p+1))
	case format >= 14 && format <= 31:
		return c.paintAt(p, c.u24(p+1))
	case format == 32:
		if paintSizes[32] >= c.ops {
			c.ops = -1
			return false
		}
		c.ops -= paintSizes[32]
		return c.paintAt(p, c.u24(p+1)) && c.paintAt(p, c.u24(p+5))
	}
	return true
}

// withoutTable returns a copy of the font data in which the table directory
// of face index no longer lists the table tag, so that parsers skip it. The
// tables themselves are unchanged.
func withoutTable(data []byte, index int, tag string) []byte {
	dir := 0
	if bytes.HasPrefix(data, []byte("ttcf")) {
		at := 12 + 4*index
		if index < 0 || len(data) < at+4 {
			return data
		}
		dir = int(binary.BigEndian.Uint32(data[at:]))
	}
	if dir < 0 || len(data) < dir+12 {
		return data
	}
	out := bytes.Clone(data)
	n := int(binary.BigEndian.Uint16(data[dir+4:]))
	for i := range n {
		rec := dir + 12 + 16*i
		if len(out) < rec+4 {
			break
		}
		if string(out[rec:rec+4]) == tag {
			// Lowercase tags are never registered, so no parser reads
			// the table under its new name.
			copy(out[rec:], bytes.ToLower([]byte(tag)))
		}
	}
	return out
}
