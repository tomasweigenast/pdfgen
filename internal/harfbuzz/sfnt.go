//go:build cgo

package harfbuzz

import (
	"encoding/binary"
	"math"
)

// validSFNT checks the container and table spans before giving a pointer to C.
// HarfBuzz sanitizes each table's internal structures when it loads the table.
func validSFNT(data []byte, index uint32) bool {
	if len(data) < 12 || len(data) > math.MaxInt32 || index > math.MaxUint16 {
		return false
	}
	offset := 0
	if string(data[:4]) == "ttcf" {
		version := binary.BigEndian.Uint32(data[4:])
		count := binary.BigEndian.Uint32(data[8:])
		if (version != 0x10000 && version != 0x20000) ||
			uint64(count) > uint64(len(data)-12)/4 || index >= count {
			return false
		}
		pos := 12 + 4*int(index)
		off := binary.BigEndian.Uint32(data[pos:])
		if off > uint32(len(data)-12) {
			return false
		}
		offset = int(off)
	} else if index != 0 {
		return false
	}

	dir := data[offset:]
	switch string(dir[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "true", "typ1":
	default:
		return false
	}
	numTables := int(binary.BigEndian.Uint16(dir[4:]))
	if numTables == 0 || numTables > (len(dir)-12)/16 {
		return false
	}
	var hasHead, hasMaxp, hasCmap bool
	for i := range numTables {
		record := dir[12+16*i:]
		start := binary.BigEndian.Uint32(record[8:])
		size := binary.BigEndian.Uint32(record[12:])
		if start > uint32(len(data)) || size > uint32(len(data))-start {
			return false
		}
		table := data[start : start+size]
		switch string(record[:4]) {
		case "head", "bhed":
			if len(table) < 54 || binary.BigEndian.Uint32(table[12:]) != 0x5F0F3CF5 {
				return false
			}
			upem := binary.BigEndian.Uint16(table[18:])
			if upem < 16 || upem > 16384 {
				return false
			}
			hasHead = true
		case "maxp", "MAXP":
			minSize := 6
			if string(record[:4]) == "MAXP" {
				minSize++
			}
			if len(table) < minSize {
				return false
			}
			switch binary.BigEndian.Uint16(table) {
			case 0:
				if binary.BigEndian.Uint16(table[2:]) != 0x5000 {
					return false
				}
			case 1:
				if len(table) < minSize+26 {
					return false
				}
			default:
				return false
			}
			hasMaxp = true
		case "cmap":
			if len(table) < 4 || binary.BigEndian.Uint16(table) != 0 {
				return false
			}
			count := int(binary.BigEndian.Uint16(table[2:]))
			if count == 0 || count > (len(table)-4)/8 {
				return false
			}
			for j := range count {
				sub := binary.BigEndian.Uint32(table[8+8*j:])
				if sub > uint32(len(table)-2) {
					return false
				}
			}
			hasCmap = true
		}
	}
	return hasHead && hasMaxp && hasCmap
}
