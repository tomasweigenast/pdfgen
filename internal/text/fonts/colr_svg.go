package fonts

import (
	"math"
	"slices"
	"strconv"

	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
)

// GlyphCOLR returns the image of glyph gid of a face with a COLR table, as a
// standalone SVG document in font units. Glyphs without color layers or
// paints are their outline filled in black. The view box is the extents of
// the glyph, so the document has no image for glyphs that cover nothing.
func (f *Face) GlyphCOLR(gid uint16) ([]byte, bool) {
	if !f.color.COLR || f.GoText.COLR == nil {
		return nil, false
	}
	ext := f.colrGlyphExtents(gid)
	x0, y0 := float32(ext.x), float32(ext.y)
	x1, y1 := x0+float32(ext.w), y0+float32(ext.h)
	xmin, xmax := min(x0, x1), max(x0, x1)
	ymin, ymax := min(y0, y1), max(y0, y1)
	if xmax <= xmin || ymax <= ymin {
		return nil, false
	}

	s := &colrSVG{face: f}
	s.init()
	w := newCOLRWalker(f, s, &s.budget)
	s.walker = w
	s.pushTransform(identity)
	if !w.paintGlyph(gid, true) {
		s.fillGlyph(gid, rgba{0, 0, 0, 255})
	}
	s.popTransform()
	return s.render(xmin, ymin, xmax-xmin, ymax-ymin), true
}

// colrSVG is a painter that writes an SVG document.
type colrSVG struct {
	face   *Face
	walker *colrWalker
	budget int64

	defs   []byte
	groups [][]byte
	// size is the length of defs and of the open groups.
	size       int
	overflowed bool

	transformOpen     []bool
	transformOverflow int

	clipRects, gradients, pathDefs int
}

func (s *colrSVG) init() {
	s.budget = colrBudget
	s.groups = [][]byte{nil}
}

func (s *colrSVG) body() *[]byte { return &s.groups[len(s.groups)-1] }

// write appends strings to buf, unless the document would grow past its
// limit: then it stops writing for good.
func (s *colrSVG) write(buf *[]byte, strs ...string) {
	n := 0
	for _, str := range strs {
		n += len(str)
	}
	if s.overflowed || s.size+n > colrMaxDocument-colrDocumentFrame {
		s.overflowed = true
		return
	}
	s.size += n
	for _, str := range strs {
		*buf = append(*buf, str...)
	}
}

// num formats v with at most p decimals and no trailing zeros.
func num(v float32, p int) string {
	threshold := float32(0.5)
	for range p {
		threshold *= 0.1
	}
	if float32(math.Abs(float64(v))) < threshold {
		v = 0
	}
	if v != v || math.IsInf(float64(v), 0) {
		return "0"
	}
	scaled := float64(v) * math.Pow10(p)
	if math.Abs(scaled) >= 9e18 {
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	}
	fl := math.Floor(scaled)
	diff := scaled - fl
	n := int64(fl)
	if diff > 0.5 || (diff == 0.5 && n&1 != 0) {
		n++
	}
	u := uint64(n)
	if n < 0 {
		u = uint64(-n)
	}
	frac := p
	for frac > 0 && u%10 == 0 {
		u /= 10
		frac--
	}
	var buf [24]byte
	i := len(buf)
	d := 0
	for {
		i--
		buf[i] = byte('0' + u%10)
		u /= 10
		d++
		if d == frac {
			i--
			buf[i] = '.'
		}
		if u == 0 && d >= frac+1 {
			break
		}
	}
	if v < 0 {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func n2(v float32) string { return num(v, 2) }

const hexDigits = "0123456789ABCDEF"

// fill returns the value of a fill attribute for c, followed by a
// fill-opacity attribute when c is not opaque.
func fill(c rgba) string {
	b := []byte{'#'}
	if c.r>>4 == c.r&15 && c.g>>4 == c.g&15 && c.b>>4 == c.b&15 {
		b = append(b, hexDigits[c.r&15], hexDigits[c.g&15], hexDigits[c.b&15])
	} else {
		for _, v := range []uint8{c.r, c.g, c.b} {
			b = append(b, hexDigits[v>>4], hexDigits[v&15])
		}
	}
	if c.a != 255 {
		b = append(b, `" fill-opacity="`...)
		b = append(b, num(float32(c.a)/255, 4)...)
	}
	return string(b)
}

func (s *colrSVG) pushTransform(t affine) {
	if s.transformOverflow > 0 {
		s.transformOverflow++
		return
	}
	if len(s.transformOpen) >= colrMaxTransforms {
		s.transformOverflow = 1
		return
	}
	abs := func(v float32) float32 { return float32(math.Abs(float64(v))) }
	opened := !(abs(t.xx-1) < 1e-6 && abs(t.yx) < 1e-6 && abs(t.xy) < 1e-6 &&
		abs(t.yy-1) < 1e-6 && abs(t.dx) < 1e-6 && abs(t.dy) < 1e-6)
	s.transformOpen = append(s.transformOpen, opened)
	if opened {
		s.write(s.body(), `<g transform="matrix(`, num(t.xx, 7), ",", num(t.yx, 7), ",", num(t.xy, 7), ",",
			num(t.yy, 7), ",", n2(t.dx), ",", n2(t.dy), ")\">\n")
	}
}

func (s *colrSVG) popTransform() {
	if s.transformOverflow > 0 {
		s.transformOverflow--
		return
	}
	if len(s.transformOpen) == 0 {
		return
	}
	opened := s.transformOpen[len(s.transformOpen)-1]
	s.transformOpen = s.transformOpen[:len(s.transformOpen)-1]
	if opened {
		s.write(s.body(), "</g>\n")
	}
}

// path returns the path data of a glyph outline. Each contour is closed
// with a line back to its start when it does not end there.
func (s *colrSVG) path(gid uint16) string {
	var b []byte
	if s.budget < 0 {
		return ""
	}
	xy := func(p ot.SegmentPoint) {
		b = append(b, n2(p.X)...)
		b = append(b, ',')
		b = append(b, n2(p.Y)...)
	}
	var start, current ot.SegmentPoint
	open := false
	closeContour := func() {
		if open {
			if current != start {
				b = append(b, 'L')
				xy(start)
			}
			b = append(b, 'Z')
		}
		open = false
	}
	for _, seg := range s.face.outline(gid) {
		if s.budget--; s.budget < 0 || len(b) > colrMaxDocument {
			break
		}
		switch seg.Op {
		case ot.SegmentOpMoveTo:
			closeContour()
			start, current = seg.Args[0], seg.Args[0]
			b = append(b, 'M')
			xy(start)
			open = true
		case ot.SegmentOpLineTo:
			b = append(b, 'L')
			xy(seg.Args[0])
			current = seg.Args[0]
		case ot.SegmentOpQuadTo:
			b = append(b, 'Q')
			xy(seg.Args[0])
			b = append(b, ' ')
			xy(seg.Args[1])
			current = seg.Args[1]
		case ot.SegmentOpCubeTo:
			b = append(b, 'C')
			xy(seg.Args[0])
			b = append(b, ' ')
			xy(seg.Args[1])
			b = append(b, ' ')
			xy(seg.Args[2])
			current = seg.Args[2]
		}
	}
	closeContour()
	return string(b)
}

func (s *colrSVG) fillGlyph(gid uint16, c rgba) {
	s.write(s.body(), `<path d="`, s.path(gid), `" fill="`, fill(c), "\"/>\n")
}

func (s *colrSVG) pushClipGlyph(gid uint16) {
	id := strconv.Itoa(s.pathDefs)
	s.pathDefs++
	s.write(&s.defs, `<path id="p`, id, `" d="`, s.path(gid), "\"/>\n",
		`<clipPath id="clip-p`, id, `"><use href="#p`, id, "\"/></clipPath>\n")
	s.write(s.body(), `<g clip-path="url(#clip-p`, id, ")\">\n")
}

func (s *colrSVG) pushClipRect(xmin, ymin, xmax, ymax float32) {
	id := strconv.Itoa(s.clipRects)
	s.clipRects++
	s.write(&s.defs, `<clipPath id="c`, id, `"><rect x="`, n2(xmin), `" y="`, n2(ymin),
		`" width="`, n2(xmax-xmin), `" height="`, n2(ymax-ymin), "\"/></clipPath>\n")
	s.write(s.body(), `<g clip-path="url(#c`, id, ")\">\n")
}

func (s *colrSVG) popClip() { s.write(s.body(), "</g>\n") }

const fullRect = `<rect x="-32767" y="-32767" width="65534" height="65534" fill="`

func (s *colrSVG) paintColor(c rgba) {
	s.write(s.body(), fullRect, fill(c), "\"/>\n")
}

// normalizedStops returns the stops of a color line sorted and spread over
// 0 to 1, with the offsets they had at both ends.
func (s *colrSVG) normalizedStops(l colorLine) (stops []colorStop, mn, mx float32, ok bool) {
	if len(l.stops) == 0 {
		return nil, 0, 0, false
	}
	stops = s.walker.stops(l)
	slices.SortStableFunc(stops, func(a, b colorStop) int {
		switch {
		case a.offset < b.offset:
			return -1
		case a.offset > b.offset:
			return 1
		}
		return 0
	})
	mn, mx = stops[0].offset, stops[0].offset
	for _, st := range stops[1:] {
		mn, mx = min(mn, st.offset), max(mx, st.offset)
	}
	if mn != mx {
		for i := range stops {
			stops[i].offset = (stops[i].offset - mn) / (mx - mn)
		}
	}
	return stops, mn, mx, true
}

func spread(e tables.Extend) string {
	switch e {
	case tables.ExtendRepeat:
		return "repeat"
	case tables.ExtendReflect:
		return "reflect"
	}
	return "pad"
}

func (s *colrSVG) writeStops(stops []colorStop) {
	for _, st := range stops {
		c := st.color
		s.write(&s.defs, `<stop offset="`, num(st.offset, 4), `" stop-color="rgb(`,
			strconv.Itoa(int(c.r)), ",", strconv.Itoa(int(c.g)), ",", strconv.Itoa(int(c.b)), `)"`)
		if c.a != 255 {
			s.write(&s.defs, ` stop-opacity="`, num(float32(c.a)/255, 4), `"`)
		}
		s.write(&s.defs, "/>\n")
	}
}

func (s *colrSVG) gradientRect(id string) {
	s.write(s.body(), fullRect, "url(#gr", id, ")\"/>\n")
}

func (s *colrSVG) linearGradient(l colorLine, x0, y0, x1, y1, x2, y2 float32) {
	stops, mn, mx, ok := s.normalizedStops(l)
	if !ok {
		return
	}
	id := strconv.Itoa(s.gradients)
	s.gradients++
	// The third point of the font sets the direction of the stripes; the
	// end point is projected on the normal to that direction.
	lx1, ly1 := x1, y1
	q2x, q2y := x2-x0, y2-y0
	if sq := q2x*q2x + q2y*q2y; sq >= 1e-6 {
		k := (q2x*(x1-x0) + q2y*(y1-y0)) / sq
		lx1, ly1 = x1-k*q2x, y1-k*q2y
	}
	gx0, gy0 := x0+mn*(lx1-x0), y0+mn*(ly1-y0)
	gx1, gy1 := x0+mx*(lx1-x0), y0+mx*(ly1-y0)
	s.write(&s.defs, `<linearGradient id="gr`, id, `" gradientUnits="userSpaceOnUse" x1="`, n2(gx0),
		`" y1="`, n2(gy0), `" x2="`, n2(gx1), `" y2="`, n2(gy1), `" spreadMethod="`, spread(l.extend), "\">\n")
	s.writeStops(stops)
	s.write(&s.defs, "</linearGradient>\n")
	s.gradientRect(id)
}

func (s *colrSVG) radialGradient(l colorLine, x0, y0, r0, x1, y1, r1 float32) {
	stops, mn, mx, ok := s.normalizedStops(l)
	if !ok {
		return
	}
	gx0, gy0, gr0 := x0+mn*(x1-x0), y0+mn*(y1-y0), r0+mn*(r1-r0)
	gx1, gy1, gr1 := x0+mx*(x1-x0), y0+mx*(y1-y0), r0+mx*(r1-r0)
	id := strconv.Itoa(s.gradients)
	s.gradients++
	s.write(&s.defs, `<radialGradient id="gr`, id, `" gradientUnits="userSpaceOnUse" cx="`, n2(gx1),
		`" cy="`, n2(gy1), `" r="`, n2(gr1), `" fx="`, n2(gx0), `" fy="`, n2(gy0))
	if gr0 > 0 {
		s.write(&s.defs, `" fr="`, n2(gr0))
	}
	s.write(&s.defs, `" spreadMethod="`, spread(l.extend), "\">\n")
	s.writeStops(stops)
	s.write(&s.defs, "</radialGradient>\n")
	s.gradientRect(id)
}

func (s *colrSVG) sweepGradient(l colorLine, cx, cy, a0, a1 float32) {
	stops, mn, mx, ok := s.normalizedStops(l)
	if !ok {
		return
	}
	ga0, ga1 := a0+mn*(a1-a0), a0+mx*(a1-a0)
	sweepTiles(stops, l.extend, ga0, ga1, func(a0 float32, c0 rgba, a1 float32, c1 rgba) {
		if !s.overflowed {
			s.sweepPatch(cx, cy, 32767, a0, c0, a1, c1)
		}
	})
}

func (s *colrSVG) pushGroup() { s.groups = append(s.groups, nil) }

func (s *colrSVG) popGroup(mode tables.CompositeMode) {
	if len(s.groups) < 2 {
		return
	}
	group := s.groups[len(s.groups)-1]
	s.groups = s.groups[:len(s.groups)-1]
	// The group is moved into its parent, so its size is counted once.
	s.size -= len(group)
	if blend := blendMode(mode); blend != "" {
		s.write(s.body(), `<g style="mix-blend-mode:`, blend, "\">\n", string(group), "</g>\n")
	} else {
		s.write(s.body(), string(group))
	}
}

// blendMode returns the CSS blend mode drawing a composite mode, or "" for
// the modes that have no equivalent, whose source is painted over.
func blendMode(mode tables.CompositeMode) string {
	switch mode {
	case tables.CompositePlus, tables.CompositeScreen:
		return "screen"
	case tables.CompositeXor, tables.CompositeDifference:
		return "difference"
	case tables.CompositeSrcOver:
		return "normal"
	case tables.CompositeOverlay:
		return "overlay"
	case tables.CompositeDarken:
		return "darken"
	case tables.CompositeLighten:
		return "lighten"
	case tables.CompositeColorDodge:
		return "color-dodge"
	case tables.CompositeColorBurn:
		return "color-burn"
	case tables.CompositeHardLight:
		return "hard-light"
	case tables.CompositeSoftLight:
		return "soft-light"
	case tables.CompositeExclusion:
		return "exclusion"
	case tables.CompositeMultiply:
		return "multiply"
	case tables.CompositeHslHue:
		return "hue"
	case tables.CompositeHslSaturation:
		return "saturation"
	case tables.CompositeHslColor:
		return "color"
	case tables.CompositeHslLuminosity:
		return "luminosity"
	}
	return ""
}

// render returns the document, with the view box at the given extents in
// font units with y up.
func (s *colrSVG) render(x, y, w, h float32) []byte {
	out := []byte(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="`)
	vy := -(y + h)
	out = append(out, n2(x)+" "+n2(vy)+" "+n2(w)+" "+n2(h)+`" width="`+n2(w)+`" height="`+n2(h)+"\">\n"...)
	if len(s.defs) > 0 {
		out = append(out, "<defs>\n"...)
		out = append(out, s.defs...)
		out = append(out, "</defs>\n"...)
	}
	out = append(out, "<g transform=\"scale(1,-1)\">\n"...)
	out = append(out, s.groups[0]...)
	out = append(out, "</g>\n</svg>\n"...)
	return out
}

type rgbaf struct{ r, g, b, a float32 }

func toF(c rgba) rgbaf {
	return rgbaf{float32(c.r) / 255, float32(c.g) / 255, float32(c.b) / 255, float32(c.a) / 255}
}

func lerpF(a, b, t float32) float32 { return a + (b-a)*t }

func lerpRGBAF(c0, c1 rgbaf, t float32) rgbaf {
	return rgbaf{lerpF(c0.r, c1.r, t), lerpF(c0.g, c1.g, t), lerpF(c0.b, c1.b, t), lerpF(c0.a, c1.a, t)}
}

func fromF(c rgbaf) rgba {
	ch := func(v float32) uint8 {
		return uint8(math.Round(float64(min(max(v, 0), 1) * 255)))
	}
	return rgba{ch(c.r), ch(c.g), ch(c.b), ch(c.a)}
}

type pt struct{ x, y float32 }

func (p pt) add(q pt) pt        { return pt{p.x + q.x, p.y + q.y} }
func (p pt) sub(q pt) pt        { return pt{p.x - q.x, p.y - q.y} }
func (p pt) scale(f float32) pt { return pt{p.x * f, p.y * f} }
func (p pt) dot(q pt) float32   { return p.x*q.x + p.y*q.y }
func cosSin(a float32) pt       { return pt{float32(math.Cos(float64(a))), float32(math.Sin(float64(a)))} }
func (p pt) normalize() pt {
	l := float32(math.Sqrt(float64(p.dot(p))))
	if l == 0 {
		return pt{}
	}
	return p.scale(1 / l)
}

// sweepPatch paints the sector of a sweep gradient between two angles as
// wedges of at most π/16, each filled with its middle color.
func (s *colrSVG) sweepPatch(cx, cy, radius, a0 float32, c0 rgba, a1 float32, c1 rgba) {
	const maxAngle = pi / 16
	center := pt{cx, cy}
	splits := int(math.Ceil(float64(float32(math.Abs(float64(a1-a0))) / maxAngle)))
	splits = max(splits, 1)
	p0 := cosSin(a0)
	f0, f1 := toF(c0), toF(c1)
	color0 := f0
	for a := range splits {
		k := (float32(a) + 1) / float32(splits)
		color1 := lerpRGBAF(f0, f1, k)
		p1 := cosSin(lerpF(a0, a1, k))
		sp0 := center.add(p0.scale(radius))
		sp1 := center.add(p1.scale(radius))
		A := p0.add(p1).normalize()
		U := pt{-A.y, A.x}
		up0, up1 := U.dot(p0), U.dot(p1)
		if math.Abs(float64(up0)) < 1e-6 || math.Abs(float64(up1)) < 1e-6 {
			p0, color0 = p1, color1
			continue
		}
		C0 := A.add(U.scale(p0.sub(A).dot(p0) / up0))
		C1 := A.add(U.scale(p1.sub(A).dot(p1) / up1))
		sc0 := center.add(C0.add(C0.sub(p0).scale(0.33333)).scale(radius))
		sc1 := center.add(C1.add(C1.sub(p1).scale(0.33333)).scale(radius))
		mid := fromF(lerpRGBAF(color0, color1, 0.5))
		s.write(s.body(), `<path d="M`, n2(center.x), ",", n2(center.y), "L", n2(sp0.x), ",", n2(sp0.y),
			"C", n2(sc0.x), ",", n2(sc0.y), " ", n2(sc1.x), ",", n2(sc1.y), " ", n2(sp1.x), ",", n2(sp1.y),
			`Z" fill="`, fill(mid), "\"/>\n")
		p0, color0 = p1, color1
	}
}

// colorLerp interpolates two colors channel by channel, rounding.
func colorLerp(c0, c1 rgba, t float32) rgba {
	ch := func(v0, v1 uint8) uint8 {
		v := float32(v0) + t*(float32(v1)-float32(v0)) + 0.5
		if !(v > 0) {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	return rgba{ch(c0.r, c1.r), ch(c0.g, c1.g), ch(c0.b, c1.b), ch(c0.a, c1.a)}
}

const maxSweepTiles = 4096

// sweepTiles splits a sweep gradient over the stops into sectors of the
// circle, from angle 0 to 2π, each between two colors.
func sweepTiles(stops []colorStop, extend tables.Extend, start, end float32, emitPatch func(a0 float32, c0 rgba, a1 float32, c1 rgba)) {
	n := len(stops)
	if n == 0 {
		return
	}
	const twoPi = 2 * pi
	emit := func(a0 float32, c0 rgba, a1 float32, c1 rgba) {
		t0, t1 := max(a0, 0), min(a1, twoPi)
		if t0 > t1 {
			return
		}
		d0, d1 := c0, c1
		if c0 != c1 {
			if t0 != a0 {
				d0 = colorLerp(c0, c1, (t0-a0)/(a1-a0))
			}
			if t1 != a1 {
				d1 = colorLerp(c0, c1, (t1-a0)/(a1-a0))
			}
		}
		emitPatch(t0, d0, t1, d1)
	}
	if start == end {
		if extend == tables.ExtendPad {
			if start > 0 {
				emit(0, stops[0].color, start, stops[0].color)
			}
			if end < twoPi {
				emit(end, stops[n-1].color, twoPi, stops[n-1].color)
			}
		}
		return
	}
	if end < start {
		start, end = end, start
		slices.Reverse(stops)
		for i := range stops {
			stops[i].offset = 1 - stops[i].offset
		}
	}
	angles := make([]float32, n)
	colors := make([]rgba, n)
	for i, st := range stops {
		angles[i] = start + st.offset*(end-start)
		colors[i] = st.color
	}

	if extend == tables.ExtendPad {
		color0 := colors[0]
		pos := 0
		for ; pos < n; pos++ {
			if angles[pos] >= 0 {
				if pos > 0 {
					f := (0 - angles[pos-1]) / (angles[pos] - angles[pos-1])
					color0 = colorLerp(colors[pos-1], colors[pos], f)
				}
				break
			}
		}
		if pos == n {
			emit(0, colors[n-1], twoPi, colors[n-1])
			return
		}
		emit(0, color0, angles[pos], colors[pos])
		for pos++; pos < n; pos++ {
			if angles[pos] <= twoPi {
				emit(angles[pos-1], colors[pos-1], angles[pos], colors[pos])
			} else {
				f := (twoPi - angles[pos-1]) / (angles[pos] - angles[pos-1])
				emit(angles[pos-1], colors[pos-1], twoPi, colorLerp(colors[pos-1], colors[pos], f))
				break
			}
		}
		if pos == n {
			emit(angles[n-1], colors[n-1], twoPi, colors[n-1])
		}
		return
	}

	span := angles[n-1] - angles[0]
	if !(math.Abs(float64(span)) >= 1e-6) {
		return
	}
	span = float32(math.Abs(float64(span)))
	if span < twoPi/maxSweepTiles {
		// The pattern repeats faster than the tiles can show: the circle
		// gets the average color of a period.
		var r, g, b, a float32
		for i := 1; i < n; i++ {
			w := (angles[i] - angles[i-1]) / span * 0.5
			r += w * (float32(colors[i-1].r) + float32(colors[i].r))
			g += w * (float32(colors[i-1].g) + float32(colors[i].g))
			b += w * (float32(colors[i-1].b) + float32(colors[i].b))
			a += w * (float32(colors[i-1].a) + float32(colors[i].a))
		}
		clamp := func(v float32) uint8 {
			return uint8(min(max(math.Trunc(float64(v)+0.5), 0), 255))
		}
		avg := rgba{clamp(r), clamp(g), clamp(b), clamp(a)}
		emit(0, avg, twoPi, avg)
		return
	}
	dk := math.Floor(-float64(max(angles[0], angles[n-1]))/float64(span)) - 1
	if !(dk >= -1e18 && dk <= 1e18) {
		return
	}
	iterations, tiles := 0, 0
	for l := int64(dk); ; l++ {
		for i := 1; i < n; i++ {
			if iterations >= 256*maxSweepTiles {
				return
			}
			iterations++
			var a0, a1 float32
			var col0, col1 rgba
			if l%2 != 0 && extend == tables.ExtendReflect {
				a0 = angles[0] + angles[n-1] - angles[n-i] + float32(l)*span
				a1 = angles[0] + angles[n-1] - angles[n-1-i] + float32(l)*span
				col0, col1 = colors[n-i], colors[n-1-i]
			} else {
				a0 = angles[i-1] + float32(l)*span
				a1 = angles[i] + float32(l)*span
				col0, col1 = colors[i-1], colors[i]
			}
			if a1 < 0 {
				continue
			}
			if tiles >= maxSweepTiles {
				return
			}
			tiles++
			switch {
			case a0 < 0:
				emit(0, colorLerp(col0, col1, (0-a0)/(a1-a0)), a1, col1)
			case a1 >= twoPi:
				emit(a0, col0, twoPi, colorLerp(col0, col1, (twoPi-a0)/(a1-a0)))
				return
			default:
				emit(a0, col0, a1, col1)
			}
		}
	}
}
