package subset

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// The TrueType instancer applies the glyph variations of gvar (with the
// deltas of untouched points inferred, "Inferred deltas for un-referenced
// point numbers") to the outlines of glyf, and the cvt variations of cvar.
// Coordinates are computed in floating point and rounded half up once, after
// all deltas are added, and advances and side bearings come from the phantom
// points, as in fontTools. Composite glyphs stay composite:
// their component offsets vary.

// maxComponentDepth bounds the nesting of composite glyphs followed to find
// the glyphs a subset needs and to compute bounding boxes.
const maxComponentDepth = 16

// Composite glyph flags (OpenType "glyf" table).
const (
	compArgWords      = 0x0001
	compArgsXY        = 0x0002
	compScale         = 0x0008
	compMore          = 0x0020
	compXYScale       = 0x0040
	compTwoByTwo      = 0x0080
	compInstructions  = 0x0100
	compScaledOffset  = 0x0800
	compUnscaledOffst = 0x1000
)

type gvarTable struct {
	b       []byte
	shared  [][]float64
	offsets []int // of each glyph's variation data, from the start of b
}

func parseGvar(b []byte, axes []axis) (*gvarTable, error) {
	if len(b) < 20 || binary.BigEndian.Uint16(b) != 1 {
		return nil, errors.New("gvar version")
	}
	if int(binary.BigEndian.Uint16(b[4:])) != len(axes) {
		return nil, errors.New("gvar axis count differs from fvar")
	}
	sharedCount := int(binary.BigEndian.Uint16(b[6:]))
	sharedAt := int(binary.BigEndian.Uint32(b[8:]))
	glyphs := int(binary.BigEndian.Uint16(b[12:]))
	long := binary.BigEndian.Uint16(b[14:])&1 != 0
	dataAt := int(binary.BigEndian.Uint32(b[16:]))
	if sharedAt+2*len(axes)*sharedCount > len(b) || dataAt > len(b) {
		return nil, errors.New("truncated gvar")
	}
	g := &gvarTable{b: b, shared: make([][]float64, sharedCount), offsets: make([]int, glyphs+1)}
	for i := range g.shared {
		t := make([]float64, len(axes))
		for a := range t {
			t[a] = f2dot14(b[sharedAt+2*(i*len(axes)+a):])
		}
		g.shared[i] = t
	}
	entry := 2
	if long {
		entry = 4
	}
	if 20+entry*(glyphs+1) > len(b) {
		return nil, errors.New("truncated gvar offsets")
	}
	for i := range g.offsets {
		var off int
		if long {
			off = int(binary.BigEndian.Uint32(b[20+4*i:]))
		} else {
			off = 2 * int(binary.BigEndian.Uint16(b[20+2*i:]))
		}
		g.offsets[i] = dataAt + off
	}
	return g, nil
}

// glyphTuples passes the scaled tuples of glyph gid, which has nPoints
// points including the phantom points, to fn.
func (g *gvarTable) glyphTuples(s tupleStore, gid, nPoints int, fn func(tuple)) error {
	if gid+1 >= len(g.offsets) {
		return nil
	}
	start, end := g.offsets[gid], g.offsets[gid+1]
	if start >= end {
		return nil
	}
	if start < 0 || end > len(g.b) || end-start < 4 {
		return errors.New("bad glyph variation data")
	}
	b := g.b[start:end]
	count := binary.BigEndian.Uint16(b)
	dataAt := int(binary.BigEndian.Uint16(b[2:]))
	if dataAt > len(b) || dataAt < 4 {
		return errors.New("bad glyph variation data")
	}
	return s.decode(count, b[4:dataAt], b[dataAt:], nPoints, 2, fn)
}

// glyfGlyph is a decoded glyph: a simple glyph's points, or a composite
// glyph's components.
type glyfGlyph struct {
	contours int // -1 for composites
	xMin     int
	x, y     []float64
	on       []bool
	ends     []int
	overlap  bool
	program  []byte // instructions

	components []component
}

type component struct {
	flags     uint16
	glyph     int
	arg1      int
	arg2      int
	transform []byte
}

func decodeGlyph(g []byte) (*glyfGlyph, error) {
	if len(g) == 0 {
		return &glyfGlyph{}, nil
	}
	if len(g) < 10 {
		return nil, errors.New("truncated glyph")
	}
	out := &glyfGlyph{
		contours: int(int16(binary.BigEndian.Uint16(g))),
		xMin:     int(int16(binary.BigEndian.Uint16(g[2:]))),
	}
	if out.contours < 0 {
		return out, decodeComposite(g[10:], out)
	}
	at := 10
	if at+2*out.contours+2 > len(g) {
		return nil, errors.New("truncated glyph")
	}
	out.ends = make([]int, out.contours)
	for i := range out.ends {
		out.ends[i] = int(binary.BigEndian.Uint16(g[at+2*i:]))
		if i > 0 && out.ends[i] <= out.ends[i-1] {
			return nil, errors.New("unsorted contour ends")
		}
	}
	at += 2 * out.contours
	n := 0
	if out.contours > 0 {
		n = out.ends[out.contours-1] + 1
	}
	progLen := int(binary.BigEndian.Uint16(g[at:]))
	at += 2
	if at+progLen > len(g) {
		return nil, errors.New("truncated instructions")
	}
	out.program = g[at : at+progLen]
	at += progLen

	flags := make([]byte, 0, n)
	for len(flags) < n {
		if at >= len(g) {
			return nil, errors.New("truncated flags")
		}
		f := g[at]
		at++
		flags = append(flags, f)
		if f&0x08 != 0 {
			if at >= len(g) {
				return nil, errors.New("truncated flags")
			}
			for r := int(g[at]); r > 0 && len(flags) < n; r-- {
				flags = append(flags, f)
			}
			at++
		}
	}
	out.on = make([]bool, n)
	out.x, out.y = make([]float64, n), make([]float64, n)
	for i, f := range flags {
		out.on[i] = f&0x01 != 0
	}
	if n > 0 {
		out.overlap = flags[0]&0x40 != 0
	}
	for dim, coords := range [][]float64{out.x, out.y} {
		short, same := byte(0x02), byte(0x10)
		if dim == 1 {
			short, same = 0x04, 0x20
		}
		v := 0
		for i, f := range flags {
			switch {
			case f&short != 0:
				if at >= len(g) {
					return nil, errors.New("truncated coordinates")
				}
				d := int(g[at])
				at++
				if f&same == 0 {
					d = -d
				}
				v += d
			case f&same == 0:
				if at+2 > len(g) {
					return nil, errors.New("truncated coordinates")
				}
				v += int(int16(binary.BigEndian.Uint16(g[at:])))
				at += 2
			}
			coords[i] = float64(v)
		}
	}
	return out, nil
}

func decodeComposite(b []byte, out *glyfGlyph) error {
	for {
		if len(b) < 4 {
			return errors.New("truncated component")
		}
		c := component{flags: binary.BigEndian.Uint16(b), glyph: int(binary.BigEndian.Uint16(b[2:]))}
		b = b[4:]
		if c.flags&compArgWords != 0 {
			if len(b) < 4 {
				return errors.New("truncated component")
			}
			c.arg1, c.arg2 = int(binary.BigEndian.Uint16(b)), int(binary.BigEndian.Uint16(b[2:]))
			if c.flags&compArgsXY != 0 {
				c.arg1, c.arg2 = int(int16(c.arg1)), int(int16(c.arg2))
			}
			b = b[4:]
		} else {
			if len(b) < 2 {
				return errors.New("truncated component")
			}
			c.arg1, c.arg2 = int(b[0]), int(b[1])
			if c.flags&compArgsXY != 0 {
				c.arg1, c.arg2 = int(int8(b[0])), int(int8(b[1]))
			}
			b = b[2:]
		}
		size := 0
		switch {
		case c.flags&compScale != 0:
			size = 2
		case c.flags&compXYScale != 0:
			size = 4
		case c.flags&compTwoByTwo != 0:
			size = 8
		}
		if len(b) < size {
			return errors.New("truncated component")
		}
		c.transform = b[:size]
		b = b[size:]
		out.components = append(out.components, c)
		if c.flags&compMore == 0 {
			break
		}
	}
	if out.components[len(out.components)-1].flags&compInstructions != 0 && len(b) >= 2 {
		n := int(binary.BigEndian.Uint16(b))
		if 2+n <= len(b) {
			out.program = b[2 : 2+n]
		}
	}
	return nil
}

// matrix returns the 2×2 transform of a component (OpenType "glyf",
// "Composite Glyph Description").
func (c component) matrix() (a, b, cc, d float64) {
	t := c.transform
	switch len(t) {
	case 2:
		s := f2dot14(t)
		return s, 0, 0, s
	case 4:
		return f2dot14(t), 0, 0, f2dot14(t[2:])
	case 8:
		return f2dot14(t), f2dot14(t[2:]), f2dot14(t[4:]), f2dot14(t[6:])
	}
	return 1, 0, 0, 1
}

// glyfInstance is the state of a TrueType instance being built.
type glyfInstance struct {
	axes     []axis
	gvar     *gvarTable
	store    tupleStore
	glyf     []byte
	loca     []int
	advances []int
	lsbs     []int

	// Results, by glyph index, for the glyphs instanced.
	data map[int][]byte
	bbox map[int][4]int
	adv  map[int][2]int // advance, left side bearing
	// empty marks glyphs without a bounding box. decoded keeps instanced
	// composites until the boxes of their components are known (simple
	// glyphs are encoded at once), and lefts the left phantom points, which
	// side bearings are measured from.
	empty   map[int]bool
	decoded map[int]*glyfGlyph
	lefts   map[int]float64
}

func readLoca(head, loca []byte, numGlyphs, glyfLen int) ([]int, error) {
	if len(head) < 54 {
		return nil, errors.New("bad head table")
	}
	long := binary.BigEndian.Uint16(head[50:]) != 0
	out := make([]int, numGlyphs+1)
	for i := range out {
		switch {
		case long && 4*i+4 <= len(loca):
			out[i] = int(binary.BigEndian.Uint32(loca[4*i:]))
		case !long && 2*i+2 <= len(loca):
			out[i] = 2 * int(binary.BigEndian.Uint16(loca[2*i:]))
		default:
			return nil, errors.New("truncated loca table")
		}
		if out[i] > glyfLen || (i > 0 && out[i] < out[i-1]) {
			return nil, errors.New("bad loca table")
		}
	}
	return out, nil
}

// readHmtx returns the advance and left side bearing of each glyph.
func readHmtx(hhea, hmtx []byte, numGlyphs int) (advances, lsbs []int, err error) {
	if len(hhea) < 36 {
		return nil, nil, errors.New("bad hhea table")
	}
	long := int(binary.BigEndian.Uint16(hhea[34:]))
	if long == 0 || long > numGlyphs {
		long = min(max(long, 1), numGlyphs)
	}
	if 4*long > len(hmtx) {
		return nil, nil, errors.New("truncated hmtx table")
	}
	advances, lsbs = make([]int, numGlyphs), make([]int, numGlyphs)
	for i := 0; i < numGlyphs; i++ {
		if i < long {
			advances[i] = int(binary.BigEndian.Uint16(hmtx[4*i:]))
			lsbs[i] = int(int16(binary.BigEndian.Uint16(hmtx[4*i+2:])))
			continue
		}
		advances[i] = advances[long-1]
		if at := 4*long + 2*(i-long); at+2 <= len(hmtx) {
			lsbs[i] = int(int16(binary.BigEndian.Uint16(hmtx[at:])))
		}
	}
	return advances, lsbs, nil
}

func (in *glyfInstance) raw(gid int) []byte {
	if gid+1 >= len(in.loca) {
		return nil
	}
	return in.glyf[in.loca[gid]:in.loca[gid+1]]
}

// closure returns glyphs and the glyphs their composites use, each once.
func (in *glyfInstance) closure(glyphs []uint16) []int {
	seen := map[int]bool{}
	var out []int
	var visit func(gid, depth int)
	visit = func(gid, depth int) {
		if seen[gid] || gid+1 >= len(in.loca) {
			return
		}
		seen[gid] = true
		out = append(out, gid)
		if depth >= maxComponentDepth {
			return
		}
		g := in.raw(gid)
		if len(g) < 10 || int16(binary.BigEndian.Uint16(g)) >= 0 {
			return
		}
		var dec glyfGlyph
		if decodeComposite(g[10:], &dec) != nil {
			return
		}
		for _, c := range dec.components {
			visit(c.glyph, depth+1)
		}
	}
	for _, g := range glyphs {
		visit(int(g), 0)
	}
	return out
}

// instanceGlyph applies the variations of glyph gid. A glyph whose data or
// variations cannot be read keeps its default outline.
func (in *glyfInstance) instanceGlyph(gid int) {
	raw := in.raw(gid)
	defer func() {
		if recover() != nil {
			delete(in.decoded, gid)
			delete(in.bbox, gid)
			delete(in.adv, gid)
			delete(in.lefts, gid)
			in.data[gid] = raw
		}
	}()
	g, err := decodeGlyph(raw)
	if err != nil {
		in.data[gid] = raw
		return
	}
	n := len(g.x)
	if g.contours < 0 {
		n = len(g.components)
	}
	leftX := float64(g.xMin - in.lsbs[gid])
	rightX := leftX + float64(in.advances[gid])
	dx, dy := make([]float64, n+4), make([]float64, n+4)
	if in.gvar != nil {
		// The points of a composite are the offsets of its components.
		origX, origY := append([]float64(nil), g.x...), append([]float64(nil), g.y...)
		ends := g.ends
		if g.contours < 0 {
			ends = nil
			for i, c := range g.components {
				origX, origY = append(origX, float64(c.arg1)), append(origY, float64(c.arg2))
				ends = append(ends, i)
			}
		}
		origX, origY = append(origX, leftX, rightX, 0, 0), append(origY, 0, 0, 0, 0)
		err := in.gvar.glyphTuples(in.store, gid, n+4, func(t tuple) {
			addDeltas(dx, dy, t, origX, origY, ends)
		})
		if err != nil {
			// Variations that cannot be read, or past the work bound,
			// leave the glyph as it is.
			clear(dx)
			clear(dy)
		}
	}
	if g.contours >= 0 {
		for i := range g.x {
			g.x[i] = otRound(g.x[i] + dx[i])
			g.y[i] = otRound(g.y[i] + dy[i])
		}
	} else {
		for i := range g.components {
			c := &g.components[i]
			if c.flags&compArgsXY != 0 {
				c.arg1 = int(otRound(float64(c.arg1) + dx[i]))
				c.arg2 = int(otRound(float64(c.arg2) + dy[i]))
			}
		}
	}
	in.decoded[gid] = g
	if g.contours >= 0 {
		in.glyphBBox(gid, 0)
		in.data[gid] = in.encode(gid)
		delete(in.decoded, gid)
	}
	newLeft, newRight := leftX+dx[n], rightX+dx[n+1]
	adv := int(otRound(newRight - newLeft))
	in.adv[gid] = [2]int{min(max(adv, 0), 0xFFFF), 0}
	in.lefts[gid] = newLeft
}

// addDeltas adds the deltas of a tuple to dx and dy, inferring those of the
// points it does not list from the points it does in the same contour
// (OpenType "gvar", "Inferred deltas for un-referenced point numbers").
// Points past the last contour, such as phantom points, are contours of their
// own.
func addDeltas(dx, dy []float64, t tuple, origX, origY []float64, ends []int) {
	if t.points == nil {
		for i := range dx {
			dx[i] += t.deltas[0][i]
			dy[i] += t.deltas[1][i]
		}
		return
	}
	n := len(dx)
	tx, ty := make([]float64, n), make([]float64, n)
	touched := make([]bool, n)
	for j, p := range t.points {
		tx[p], ty[p], touched[p] = t.deltas[0][j], t.deltas[1][j], true
	}
	start := 0
	contour := func(end int) {
		iupContour(tx[start:end+1], touched[start:end+1], origX[start:end+1])
		iupContour(ty[start:end+1], touched[start:end+1], origY[start:end+1])
		start = end + 1
	}
	for _, e := range ends {
		if e >= n {
			break
		}
		contour(e)
	}
	for start < n {
		contour(start)
	}
	for i := range dx {
		dx[i] += tx[i]
		dy[i] += ty[i]
	}
}

// iupContour infers the deltas of the untouched points of one contour along
// one axis.
func iupContour(d []float64, touched []bool, c []float64) {
	var refs []int
	for i, t := range touched {
		if t {
			refs = append(refs, i)
		}
	}
	if len(refs) == 0 || len(refs) == len(d) {
		return // all zero, or nothing to infer
	}
	for k, r1 := range refs {
		r2 := refs[(k+1)%len(refs)]
		// The untouched points between r1 and r2, going forward and
		// wrapping around.
		for i := (r1 + 1) % len(d); i != r2; i = (i + 1) % len(d) {
			d[i] = iupPoint(c[i], c[r1], d[r1], c[r2], d[r2])
		}
	}
}

func iupPoint(x, x1, d1, x2, d2 float64) float64 {
	if x1 == x2 {
		if d1 == d2 {
			return d1
		}
		return 0
	}
	if x1 > x2 {
		x1, x2, d1, d2 = x2, x1, d2, d1
	}
	switch {
	case x <= x1:
		return d1
	case x >= x2:
		return d2
	}
	return d1 + (x-x1)*((d2-d1)/(x2-x1))
}

// glyphBBox returns the bounding box of an instanced glyph, and false for an
// empty one. Composite boxes are the union of the boxes of their components,
// transformed.
func (in *glyfInstance) glyphBBox(gid, depth int) ([4]int, bool) {
	if b, ok := in.bbox[gid]; ok {
		return b, true
	}
	g := in.decoded[gid]
	if g == nil || depth > maxComponentDepth || in.empty[gid] {
		return [4]int{}, false
	}
	// Marked empty while it is measured, a glyph that uses itself does not
	// recurse; every box is computed once.
	in.empty[gid] = true
	var box [4]float64
	have := false
	add := func(x, y float64) {
		if !have {
			box, have = [4]float64{x, y, x, y}, true
			return
		}
		box = [4]float64{min(box[0], x), min(box[1], y), max(box[2], x), max(box[3], y)}
	}
	if g.contours >= 0 {
		for i := range g.x {
			add(g.x[i], g.y[i])
		}
	} else {
		for _, c := range g.components {
			sub, ok := in.glyphBBox(c.glyph, depth+1)
			if !ok {
				continue
			}
			a, b, cc, d := c.matrix()
			ox, oy := 0.0, 0.0
			if c.flags&compArgsXY != 0 {
				ox, oy = float64(c.arg1), float64(c.arg2)
				if c.flags&compScaledOffset != 0 && c.flags&compUnscaledOffst == 0 {
					ox, oy = a*ox+cc*oy, b*ox+d*oy
				}
			}
			for _, p := range [][2]int{{sub[0], sub[1]}, {sub[0], sub[3]}, {sub[2], sub[1]}, {sub[2], sub[3]}} {
				x, y := float64(p[0]), float64(p[1])
				add(otRound(a*x+cc*y+ox), otRound(b*x+d*y+oy))
			}
		}
	}
	if !have {
		return [4]int{}, false
	}
	out := [4]int{int(box[0]), int(box[1]), int(box[2]), int(box[3])}
	delete(in.empty, gid)
	in.bbox[gid] = out
	return out, true
}

// encode writes an instanced glyph. A glyph whose coordinates, or the
// differences between consecutive points, no longer fit in 16 bits keeps
// its default outline.
func (in *glyfInstance) encode(gid int) []byte {
	g := in.decoded[gid]
	if g == nil {
		return in.data[gid]
	}
	if g.contours == 0 {
		return nil
	}
	box, _ := in.glyphBBox(gid, 0)
	for _, v := range box {
		if v < math.MinInt16 || v > math.MaxInt16 {
			return in.raw(gid)
		}
	}
	px, py := 0.0, 0.0
	for i := range g.x {
		if math.Abs(g.x[i]-px) > math.MaxInt16 || math.Abs(g.y[i]-py) > math.MaxInt16 {
			return in.raw(gid)
		}
		px, py = g.x[i], g.y[i]
	}
	for _, c := range g.components {
		if c.flags&compArgsXY != 0 && (c.arg1 < math.MinInt16 || c.arg1 > math.MaxInt16 || c.arg2 < math.MinInt16 || c.arg2 > math.MaxInt16) {
			return in.raw(gid)
		}
	}
	out := binary.BigEndian.AppendUint16(nil, uint16(int16(g.contours)))
	for _, v := range box {
		out = binary.BigEndian.AppendUint16(out, uint16(int16(v)))
	}
	if g.contours < 0 {
		return encodeComposite(out, g)
	}
	for _, e := range g.ends {
		out = binary.BigEndian.AppendUint16(out, uint16(e))
	}
	out = binary.BigEndian.AppendUint16(out, uint16(len(g.program)))
	out = append(out, g.program...)
	return encodeSimple(out, g)
}

// encodeSimple appends the flags and coordinates of a simple glyph, with
// short and repeated forms where they fit.
func encodeSimple(out []byte, g *glyfGlyph) []byte {
	n := len(g.x)
	flags := make([]byte, n)
	var xs, ys []byte
	px, py := 0, 0
	for i := 0; i < n; i++ {
		var f byte
		if g.on[i] {
			f |= 0x01
		}
		if i == 0 && g.overlap {
			f |= 0x40
		}
		x, y := int(g.x[i]), int(g.y[i])
		for dim, d := range []int{x - px, y - py} {
			short, same := byte(0x02), byte(0x10)
			buf := &xs
			if dim == 1 {
				short, same, buf = 0x04, 0x20, &ys
			}
			switch {
			case d == 0:
				f |= same
			case d >= -255 && d <= 255:
				f |= short
				if d > 0 {
					f |= same
				} else {
					d = -d
				}
				*buf = append(*buf, byte(d))
			default:
				*buf = binary.BigEndian.AppendUint16(*buf, uint16(int16(d)))
			}
		}
		px, py = x, y
		flags[i] = f
	}
	for i := 0; i < n; {
		j := i + 1
		for j < n && flags[j] == flags[i] && j-i <= 255 {
			j++
		}
		if j-i > 2 {
			out = append(out, flags[i]|0x08, byte(j-i-1))
		} else {
			out = append(out, flags[i:j]...)
		}
		i = j
	}
	out = append(out, xs...)
	return append(out, ys...)
}

func encodeComposite(out []byte, g *glyfGlyph) []byte {
	for i, c := range g.components {
		flags := c.flags &^ compArgWords
		words := false
		if c.flags&compArgsXY != 0 {
			words = c.arg1 < -128 || c.arg1 > 127 || c.arg2 < -128 || c.arg2 > 127
		} else {
			words = c.arg1 > 255 || c.arg2 > 255
		}
		if words {
			flags |= compArgWords
		}
		if i < len(g.components)-1 {
			flags |= compMore
		} else {
			flags &^= compMore
		}
		out = binary.BigEndian.AppendUint16(out, flags)
		out = binary.BigEndian.AppendUint16(out, uint16(c.glyph))
		if words {
			out = binary.BigEndian.AppendUint16(out, uint16(int16(c.arg1)))
			out = binary.BigEndian.AppendUint16(out, uint16(int16(c.arg2)))
		} else {
			out = append(out, byte(c.arg1), byte(c.arg2))
		}
		out = append(out, c.transform...)
	}
	if g.components[len(g.components)-1].flags&compInstructions != 0 {
		out = binary.BigEndian.AppendUint16(out, uint16(len(g.program)))
		out = append(out, g.program...)
	}
	return out
}

// instanceGlyf returns the glyf, loca, hmtx and hhea tables (and cvt, when
// the font has cvar) of the instance, with the glyphs of keep instanced and
// the others empty. hhea gets one long metric per glyph.
func instanceGlyf(tables map[string][]byte, axes []axis, keep []uint16, all bool) error {
	numGlyphs, err := glyphCountOf(tables)
	if err != nil {
		return err
	}
	in := &glyfInstance{
		axes: axes, glyf: tables["glyf"],
		data: map[int][]byte{}, bbox: map[int][4]int{}, adv: map[int][2]int{}, decoded: map[int]*glyfGlyph{},
		empty: map[int]bool{},
		lefts: map[int]float64{},
	}
	work := 0
	in.store = tupleStore{axes: axes, work: &work}
	if in.loca, err = readLoca(tables["head"], tables["loca"], numGlyphs, len(in.glyf)); err != nil {
		return err
	}
	if in.advances, in.lsbs, err = readHmtx(tables["hhea"], tables["hmtx"], numGlyphs); err != nil {
		return err
	}
	if gv, ok := tables["gvar"]; ok {
		if in.gvar, err = parseGvar(gv, axes); err != nil {
			return err
		}
		in.store.shared = in.gvar.shared
	}

	var glyphs []int
	if all {
		glyphs = make([]int, numGlyphs)
		for i := range glyphs {
			glyphs[i] = i
		}
	} else {
		glyphs = in.closure(keep)
	}
	for _, gid := range glyphs {
		in.instanceGlyph(gid)
	}
	encoded := make(map[int][]byte, len(glyphs))
	for _, gid := range glyphs {
		data := in.encode(gid)
		encoded[gid] = data
		if left, ok := in.lefts[gid]; ok {
			a := in.adv[gid]
			xMin := 0
			if box, ok := in.glyphBBox(gid, 0); ok {
				xMin = box[0]
			}
			a[1] = int(otRound(float64(xMin) - left))
			in.adv[gid] = a
		}
	}

	var glyf, loca, hmtx []byte
	for gid := 0; gid < numGlyphs; gid++ {
		loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
		glyf = append(glyf, encoded[gid]...)
		for len(glyf)%4 != 0 {
			glyf = append(glyf, 0)
		}
		adv, lsb := in.advances[gid], in.lsbs[gid]
		if a, ok := in.adv[gid]; ok {
			adv, lsb = a[0], a[1]
		}
		hmtx = binary.BigEndian.AppendUint16(hmtx, uint16(adv))
		hmtx = binary.BigEndian.AppendUint16(hmtx, uint16(int16(min(max(lsb, math.MinInt16), math.MaxInt16))))
	}
	loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
	head := append([]byte(nil), tables["head"]...)
	binary.BigEndian.PutUint16(head[50:], 1)
	hhea := append([]byte(nil), tables["hhea"]...)
	binary.BigEndian.PutUint16(hhea[34:], uint16(numGlyphs))
	tables["glyf"], tables["loca"], tables["hmtx"], tables["head"], tables["hhea"] = glyf, loca, hmtx, head, hhea

	if cvar, ok := tables["cvar"]; ok {
		if cvt, err := instanceCvt(tables["cvt "], cvar, in.store); err == nil {
			tables["cvt "] = cvt
		}
	}
	return nil
}

// instanceCvt applies cvar to the control values. Like fontTools,
// each control value moves by its rounded total delta.
func instanceCvt(cvt, cvar []byte, s tupleStore) ([]byte, error) {
	if len(cvar) < 8 || binary.BigEndian.Uint16(cvar) != 1 {
		return nil, errors.New("cvar version")
	}
	count := binary.BigEndian.Uint16(cvar[4:])
	dataAt := int(binary.BigEndian.Uint16(cvar[6:]))
	if dataAt > len(cvar) || dataAt < 8 {
		return nil, errors.New("bad cvar")
	}
	n := len(cvt) / 2
	s.shared = nil
	deltas := make([]float64, n)
	err := s.decode(count, cvar[8:dataAt], cvar[dataAt:], n, 1, func(t tuple) {
		for j, d := range t.deltas[0] {
			p := j
			if t.points != nil {
				p = t.points[j]
			}
			deltas[p] += d
		}
	})
	if err != nil {
		return nil, err
	}
	out := append([]byte(nil), cvt...)
	for i, d := range deltas {
		v := int(int16(binary.BigEndian.Uint16(cvt[2*i:]))) + int(otRound(d))
		binary.BigEndian.PutUint16(out[2*i:], uint16(int16(min(max(v, math.MinInt16), math.MaxInt16))))
	}
	return out, nil
}

// glyphCountOf returns the glyph count of maxp.
func glyphCountOf(tables map[string][]byte) (int, error) {
	maxp := tables["maxp"]
	if len(maxp) < 6 {
		return 0, fmt.Errorf("missing maxp table")
	}
	return int(binary.BigEndian.Uint16(maxp[4:])), nil
}
