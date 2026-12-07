package subset

import (
	"encoding/binary"
	"errors"
)

// Tuple variation stores, the variation data of gvar and cvar (OpenType
// "Tuple Variation Store").

const (
	tupleSharedPoints  = 0x8000
	tupleCountMask     = 0x0FFF
	tupleEmbeddedPeak  = 0x8000
	tupleIntermediate  = 0x4000
	tuplePrivatePoints = 0x2000
	tupleIndexMask     = 0x0FFF
)

// maxDeltaWork bounds the deltas an instance applies, counted for every
// point of the glyph in each tuple, as inferred deltas touch them all: a
// small tuple variation store can repeat tuples over glyphs of many points.
// Glyphs past the bound keep their default outline.
const maxDeltaWork = 1 << 26

var errDeltaWork = errors.New("too many deltas")

// tuple is one scaled tuple variation: the points it moves (nil for all of
// them) and their deltas, one slice per coordinate, already multiplied by the
// scalar of the tuple at the instance.
type tuple struct {
	points []int
	deltas [][]float64
}

// tupleStore holds what decoding the tuples of a store needs.
type tupleStore struct {
	axes   []axis
	shared [][]float64 // peak tuples shared by the glyphs of gvar
	// work counts the deltas decoded, against maxDeltaWork.
	work *int
}

// decode reads the tuple variations of a store and passes each to fn, one
// at a time: count is the tupleVariationCount field, headers the data that
// follows dataOffset (the tuple variation headers), and data the serialized
// data. Points are numbered below nPoints; dims is 2 for gvar (x and y) and
// 1 for cvar. Tuples whose scalar is zero at the instance are skipped.
func (s tupleStore) decode(count uint16, headers, data []byte, nPoints, dims int, fn func(tuple)) error {
	n := int(count & tupleCountMask)
	var shared []int
	sharedAll := false
	if count&tupleSharedPoints != 0 {
		var err error
		if shared, sharedAll, data, err = readPackedPoints(data, nPoints); err != nil {
			return err
		}
	}
	axisCount := len(s.axes)
	for i := 0; i < n; i++ {
		if len(headers) < 4 {
			return errors.New("truncated tuple variation header")
		}
		size := int(binary.BigEndian.Uint16(headers))
		index := binary.BigEndian.Uint16(headers[2:])
		headers = headers[4:]
		var peak []float64
		if index&tupleEmbeddedPeak != 0 {
			if len(headers) < 2*axisCount {
				return errors.New("truncated peak tuple")
			}
			peak = make([]float64, axisCount)
			for a := range peak {
				peak[a] = f2dot14(headers[2*a:])
			}
			headers = headers[2*axisCount:]
		} else {
			k := int(index & tupleIndexMask)
			if k >= len(s.shared) {
				return errors.New("shared tuple index out of range")
			}
			peak = s.shared[k]
		}
		var start, end []float64
		if index&tupleIntermediate != 0 {
			if len(headers) < 4*axisCount {
				return errors.New("truncated intermediate tuple")
			}
			start, end = make([]float64, axisCount), make([]float64, axisCount)
			for a := range start {
				start[a] = f2dot14(headers[2*a:])
				end[a] = f2dot14(headers[2*(axisCount+a):])
			}
			headers = headers[4*axisCount:]
		}
		if size > len(data) {
			return errors.New("truncated tuple variation data")
		}
		tupleData := data[:size]
		data = data[size:]

		scalar := 1.0
		for a := range s.axes {
			p := peak[a]
			lo, hi := min(p, 0), max(p, 0)
			if start != nil {
				lo, hi = start[a], end[a]
			}
			scalar *= axisScalar(s.axes[a].normalized, lo, p, hi)
		}
		if scalar == 0 {
			continue
		}

		points, all := shared, sharedAll
		if index&tuplePrivatePoints != 0 {
			var err error
			if points, all, tupleData, err = readPackedPoints(tupleData, nPoints); err != nil {
				return err
			}
		}
		k := len(points)
		if all {
			k, points = nPoints, nil
		} else if points == nil {
			points = []int{}
		}
		// Every point of the glyph is touched, inferred deltas included.
		*s.work += nPoints
		if *s.work > maxDeltaWork {
			return errDeltaWork
		}
		t := tuple{points: points, deltas: make([][]float64, dims)}
		for d := range t.deltas {
			var err error
			if t.deltas[d], tupleData, err = readPackedDeltas(tupleData, k, scalar); err != nil {
				return err
			}
		}
		fn(t)
	}
	return nil
}

// readPackedPoints reads packed point numbers. all reports the "all points"
// encoding.
func readPackedPoints(b []byte, nPoints int) (points []int, all bool, rest []byte, err error) {
	if len(b) < 1 {
		return nil, false, nil, errors.New("truncated point numbers")
	}
	count := int(b[0])
	b = b[1:]
	if count == 0 {
		return nil, true, b, nil
	}
	if count&0x80 != 0 {
		if len(b) < 1 {
			return nil, false, nil, errors.New("truncated point numbers")
		}
		count = (count&0x7F)<<8 | int(b[0])
		b = b[1:]
	}
	points = make([]int, 0, min(count, len(b)))
	p := 0
	for read := 0; read < count; {
		if len(b) < 1 {
			return nil, false, nil, errors.New("truncated point numbers")
		}
		control := b[0]
		b = b[1:]
		run := int(control&0x7F) + 1
		size := 1
		if control&0x80 != 0 {
			size = 2
		}
		if len(b) < run*size {
			return nil, false, nil, errors.New("truncated point numbers")
		}
		for j := 0; j < run && read < count; j++ {
			if size == 2 {
				p += int(binary.BigEndian.Uint16(b[2*j:]))
			} else {
				p += int(b[j])
			}
			if p >= nPoints {
				return nil, false, nil, errors.New("point number out of range")
			}
			points = append(points, p)
			read++
		}
		b = b[run*size:]
	}
	return points, false, b, nil
}

// readPackedDeltas reads n packed deltas and scales them.
func readPackedDeltas(b []byte, n int, scalar float64) ([]float64, []byte, error) {
	out := make([]float64, 0, n)
	for len(out) < n {
		if len(b) < 1 {
			return nil, nil, errors.New("truncated deltas")
		}
		control := b[0]
		b = b[1:]
		run := min(int(control&0x3F)+1, n-len(out))
		switch control & 0xC0 {
		case 0x80: // zeros
			for j := 0; j < run; j++ {
				out = append(out, 0)
			}
			continue
		case 0x00: // bytes
			if len(b) < int(control&0x3F)+1 {
				return nil, nil, errors.New("truncated deltas")
			}
			for j := 0; j < run; j++ {
				out = append(out, float64(int8(b[j]))*scalar)
			}
			b = b[int(control&0x3F)+1:]
		case 0x40: // words
			if len(b) < 2*(int(control&0x3F)+1) {
				return nil, nil, errors.New("truncated deltas")
			}
			for j := 0; j < run; j++ {
				out = append(out, float64(int16(binary.BigEndian.Uint16(b[2*j:])))*scalar)
			}
			b = b[2*(int(control&0x3F)+1):]
		default: // longs
			if len(b) < 4*(int(control&0x3F)+1) {
				return nil, nil, errors.New("truncated deltas")
			}
			for j := 0; j < run; j++ {
				out = append(out, float64(int32(binary.BigEndian.Uint32(b[4*j:])))*scalar)
			}
			b = b[4*(int(control&0x3F)+1):]
		}
	}
	return out, b, nil
}
