package subset

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// Variation data shared by the glyf and CFF2 instancers: the design space
// (fvar, avar), normalized coordinates, regions and item variation stores
// (OpenType "OpenType Font Variations Common Table Formats").

// Coord is the value of a variation axis, in the design units of fvar.
type Coord struct {
	// Tag is the four-letter axis tag, such as "wght".
	Tag   string
	Value float64
}

// maxAxes bounds the axes of a design space. Fonts ship a handful; the bound
// keeps the cost of a region proportional to its data.
const maxAxes = 64

// varTables are the tables that describe how a font varies. A static
// instance has none of them.
var varTables = []string{"fvar", "gvar", "avar", "cvar", "HVAR", "VVAR", "MVAR", "STAT"}

type axis struct {
	tag               string
	min, def, max     float64
	segments          [][2]float64 // avar map, normalized from -> to
	hasSegments       bool
	normalized, value float64
}

// otRound rounds half up, as fontTools rounds coordinates.
func otRound(v float64) float64 { return math.Floor(v + 0.5) }

func f2dot14(b []byte) float64 { return float64(int16(binary.BigEndian.Uint16(b))) / 16384 }

func fixed1616(b []byte) float64 { return float64(int32(binary.BigEndian.Uint32(b))) / 65536 }

// parseDesignSpace reads the axes of fvar and the maps of avar, and
// normalizes coords (OpenType "Coordinate scales and normalization"). Axes
// the coordinates do not name stay at their default. Normalized values are
// quantized to F2Dot14 after the avar map.
func parseDesignSpace(tables map[string][]byte, coords []Coord) ([]axis, error) {
	fvar := tables["fvar"]
	if len(fvar) < 16 {
		return nil, errors.New("fvar too short")
	}
	if binary.BigEndian.Uint16(fvar) != 1 {
		return nil, errors.New("fvar version")
	}
	axesAt := int(binary.BigEndian.Uint16(fvar[4:]))
	count := int(binary.BigEndian.Uint16(fvar[8:]))
	size := int(binary.BigEndian.Uint16(fvar[10:]))
	if count == 0 || count > maxAxes || size < 20 || axesAt+count*size > len(fvar) {
		return nil, fmt.Errorf("fvar with %d axes", count)
	}
	axes := make([]axis, count)
	for i := range axes {
		rec := fvar[axesAt+i*size:]
		a := axis{
			tag: string(rec[:4]),
			min: fixed1616(rec[4:]), def: fixed1616(rec[8:]), max: fixed1616(rec[12:]),
		}
		if a.min > a.def || a.def > a.max {
			return nil, fmt.Errorf("fvar axis %q range", a.tag)
		}
		a.value = a.def
		axes[i] = a
	}
	if avar, ok := tables["avar"]; ok {
		if err := parseAvar(avar, axes); err != nil {
			return nil, fmt.Errorf("avar: %w", err)
		}
	}
	for _, c := range coords {
		for i := range axes {
			if axes[i].tag == c.Tag && !math.IsNaN(c.Value) {
				axes[i].value = c.Value
			}
		}
	}
	for i := range axes {
		a := &axes[i]
		v := math.Max(a.min, math.Min(a.max, a.value))
		var n float64
		switch {
		case v < a.def:
			n = (v - a.def) / (a.def - a.min)
		case v > a.def:
			n = (v - a.def) / (a.max - a.def)
		}
		if a.hasSegments {
			n = piecewiseLinear(n, a.segments)
		}
		a.normalized = otRound(n*16384) / 16384
	}
	return axes, nil
}

func parseAvar(b []byte, axes []axis) error {
	if len(b) < 8 {
		return errors.New("too short")
	}
	if binary.BigEndian.Uint16(b) != 1 {
		// Version 2 maps coordinates through an item variation store; its
		// instances are not supported.
		return fmt.Errorf("%w: avar version %d", ErrUnsupported, binary.BigEndian.Uint16(b))
	}
	if int(binary.BigEndian.Uint16(b[6:])) != len(axes) {
		return errors.New("axis count differs from fvar")
	}
	at := 8
	for i := range axes {
		if at+2 > len(b) {
			return errors.New("truncated")
		}
		n := int(binary.BigEndian.Uint16(b[at:]))
		at += 2
		if at+4*n > len(b) {
			return errors.New("truncated")
		}
		segs := make([][2]float64, n)
		for j := range segs {
			segs[j] = [2]float64{f2dot14(b[at:]), f2dot14(b[at+2:])}
			at += 4
			if j > 0 && segs[j][0] < segs[j-1][0] {
				return errors.New("unsorted map")
			}
		}
		axes[i].segments, axes[i].hasSegments = segs, n > 0
	}
	return nil
}

// piecewiseLinear maps v through sorted (from, to) pairs, extending the
// first and last segments as offsets.
func piecewiseLinear(v float64, segs [][2]float64) float64 {
	for _, s := range segs {
		if s[0] == v {
			return s[1]
		}
	}
	if v < segs[0][0] {
		return v + segs[0][1] - segs[0][0]
	}
	last := segs[len(segs)-1]
	if v > last[0] {
		return v + last[1] - last[0]
	}
	for j := 1; j < len(segs); j++ {
		a, b := segs[j-1], segs[j]
		if v < b[0] {
			return a[1] + (b[1]-a[1])*(v-a[0])/(b[0]-a[0])
		}
	}
	return v
}

// axisScalar is the contribution of one axis to the scalar of a region
// with the given start, peak and end (OpenType "Algorithm for interpolation
// of instance values").
func axisScalar(v, start, peak, end float64) float64 {
	switch {
	case peak == 0, start > peak, peak > end, start < 0 && end > 0, v == peak:
		return 1
	case v <= start, v >= end:
		return 0
	case v < peak:
		return (v - start) / (peak - start)
	default:
		return (end - v) / (end - peak)
	}
}

// itemStore is an item variation store reduced to what an instance needs:
// the scalar of each region, and the delta sets.
type itemStore struct {
	b       []byte // the store, from its start
	scalars []float64
	data    []itemData
}

type itemData struct {
	at        int // first delta set
	count     int
	words     int // delta columns stored as words (or longs)
	long      bool
	regions   []byte // region indices, 2 bytes each
	rowLength int
}

// maxStoreRegions bounds the region references of all the item variation
// data of a store, which data offsets that share their bytes could
// otherwise multiply.
const maxStoreRegions = 1 << 20

// parseItemStore reads the item variation store at b and computes its region
// scalars at the normalized coordinates of axes.
func parseItemStore(b []byte, axes []axis) (*itemStore, error) {
	if len(b) < 8 || binary.BigEndian.Uint16(b) != 1 {
		return nil, errors.New("item variation store format")
	}
	regionsAt := int(binary.BigEndian.Uint32(b[2:]))
	n := int(binary.BigEndian.Uint16(b[6:]))
	if 8+4*n > len(b) || regionsAt < 0 || regionsAt+4 > len(b) {
		return nil, errors.New("truncated item variation store")
	}
	axisCount := int(binary.BigEndian.Uint16(b[regionsAt:]))
	regionCount := int(binary.BigEndian.Uint16(b[regionsAt+2:]))
	// Without axes, at the default instance of a font without fvar, every
	// region has a zero scalar.
	if axes != nil && axisCount != len(axes) {
		return nil, errors.New("region axis count differs from fvar")
	}
	if regionsAt+4+regionCount*axisCount*6 > len(b) {
		return nil, errors.New("truncated region list")
	}
	s := &itemStore{b: b, scalars: make([]float64, regionCount)}
	for r := range s.scalars {
		if axes == nil {
			continue
		}
		scalar := 1.0
		for a := range axes {
			rec := b[regionsAt+4+(r*axisCount+a)*6:]
			scalar *= axisScalar(axes[a].normalized, f2dot14(rec), f2dot14(rec[2:]), f2dot14(rec[4:]))
		}
		s.scalars[r] = scalar
	}
	s.data = make([]itemData, n)
	total := 0
	for i := range s.data {
		at := int(binary.BigEndian.Uint32(b[8+4*i:]))
		if at == 0 {
			continue // a null offset: no data
		}
		if at+6 > len(b) {
			return nil, errors.New("truncated item variation data")
		}
		d := itemData{count: int(binary.BigEndian.Uint16(b[at:]))}
		words := binary.BigEndian.Uint16(b[at+2:])
		d.long, d.words = words&0x8000 != 0, int(words&0x7FFF)
		nRegions := int(binary.BigEndian.Uint16(b[at+4:]))
		if d.words > nRegions || at+6+2*nRegions > len(b) {
			return nil, errors.New("bad item variation data")
		}
		if total += nRegions; total > maxStoreRegions {
			return nil, errors.New("too many item variation regions")
		}
		d.regions = b[at+6 : at+6+2*nRegions]
		for j := 0; j < nRegions; j++ {
			if int(binary.BigEndian.Uint16(d.regions[2*j:])) >= regionCount {
				return nil, errors.New("region index out of range")
			}
		}
		wordSize, shortSize := 2, 1
		if d.long {
			wordSize, shortSize = 4, 2
		}
		d.rowLength = d.words*wordSize + (nRegions-d.words)*shortSize
		d.at = at + 6 + 2*nRegions
		if d.at+d.count*d.rowLength > len(b) {
			return nil, errors.New("truncated delta sets")
		}
		s.data[i] = d
	}
	return s, nil
}

// delta returns the interpolated delta of item inner of data outer, or 0 for
// an index outside the store (OpenType treats 0xFFFF/0xFFFF as "no
// variation").
func (s *itemStore) delta(outer, inner int) float64 {
	if outer >= len(s.data) || inner >= s.data[outer].count {
		return 0
	}
	d := s.data[outer]
	row := s.b[d.at+inner*d.rowLength:]
	var sum float64
	for j := 0; j < len(d.regions)/2; j++ {
		r := int(binary.BigEndian.Uint16(d.regions[2*j:]))
		var v float64
		switch {
		case d.long && j < d.words:
			v = float64(int32(binary.BigEndian.Uint32(row)))
			row = row[4:]
		case d.long, j < d.words:
			v = float64(int16(binary.BigEndian.Uint16(row)))
			row = row[2:]
		default:
			v = float64(int8(row[0]))
			row = row[1:]
		}
		sum += v * s.scalars[r]
	}
	return sum
}

// regionScalars returns the scalars of the regions of data outer, in the
// order a CFF2 blend lists its deltas.
func (s *itemStore) regionScalars(outer int) ([]float64, bool) {
	if outer < 0 || outer >= len(s.data) {
		return nil, false
	}
	regions := s.data[outer].regions
	out := make([]float64, len(regions)/2)
	for j := range out {
		out[j] = s.scalars[binary.BigEndian.Uint16(regions[2*j:])]
	}
	return out, true
}

// deltaSetIndexMap maps glyph or item indices to (outer, inner) indices of
// an item variation store; a nil map is the identity on inner indices of
// data 0.
type deltaSetIndexMap struct {
	b         []byte
	count     int
	entrySize int
	innerBits int
}

func parseDeltaSetIndexMap(b []byte) (*deltaSetIndexMap, error) {
	if len(b) < 4 {
		return nil, errors.New("truncated delta set index map")
	}
	m := &deltaSetIndexMap{}
	format, flags := b[0], b[1]
	at := 4
	switch format {
	case 0:
		m.count = int(binary.BigEndian.Uint16(b[2:]))
	case 1:
		if len(b) < 6 {
			return nil, errors.New("truncated delta set index map")
		}
		m.count = int(binary.BigEndian.Uint32(b[2:]))
		at = 6
	default:
		return nil, errors.New("delta set index map format")
	}
	m.entrySize = int(flags>>4&3) + 1
	m.innerBits = int(flags&0xF) + 1
	if at+m.count*m.entrySize > len(b) {
		return nil, errors.New("truncated delta set index map")
	}
	m.b = b[at:]
	return m, nil
}

func (m *deltaSetIndexMap) lookup(i int) (outer, inner int) {
	if m == nil {
		return 0, i
	}
	if m.count == 0 {
		return 0xFFFF, 0xFFFF
	}
	if i >= m.count {
		i = m.count - 1
	}
	var v int
	for _, c := range m.b[i*m.entrySize : (i+1)*m.entrySize] {
		v = v<<8 | int(c)
	}
	return v >> m.innerBits, v & (1<<m.innerBits - 1)
}
