package fonts

import (
	"encoding/binary"
	"math"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
)

// Limits on the work done to paint one COLR glyph. Paint graphs can share and
// nest paints, and reference glyphs and layers in cycles, so a hostile font
// could otherwise make painting a glyph endless or its image huge.
const (
	// colrMaxDepth is the deepest nesting of paints.
	colrMaxDepth = 64
	// colrMaxEdges is the number of paints visited for one glyph.
	colrMaxEdges = 16384
	// colrBudget bounds the outline segments and color stops read for one
	// glyph.
	colrBudget = 1 << 25
	// colrMaxDocument is the size in bytes of the image of one glyph.
	colrMaxDocument = 4 << 20
	// colrDocumentFrame is the room kept in colrMaxDocument for the root
	// element and the definitions wrapper.
	colrDocumentFrame = 1024
	// colrMaxTransforms is the deepest nesting of written transforms.
	colrMaxTransforms = 64
)

// hasCOLRData reports whether the raw COLR table has color glyphs: base glyph
// records of version 0, or base glyph paints of version 1.
func hasCOLRData(raw []byte) bool {
	if len(raw) < 14 {
		return false
	}
	if binary.BigEndian.Uint16(raw[2:]) > 0 {
		return true
	}
	if binary.BigEndian.Uint16(raw) < 1 || len(raw) < 18 {
		return false
	}
	offset := int(binary.BigEndian.Uint32(raw[14:]))
	return offset != 0 && offset+4 <= len(raw) && binary.BigEndian.Uint32(raw[offset:]) > 0
}

// rgba is a color with straight alpha.
type rgba struct{ r, g, b, a uint8 }

// affine is the transform x' = xx·x + xy·y + dx, y' = yx·x + yy·y + dy.
type affine struct{ xx, yx, xy, yy, dx, dy float32 }

var identity = affine{1, 0, 0, 1, 0, 0}

// mul returns t applied after o.
func (t affine) mul(o affine) affine {
	return affine{
		t.xx*o.xx + t.xy*o.yx,
		t.yx*o.xx + t.yy*o.yx,
		t.xx*o.xy + t.xy*o.yy,
		t.yx*o.xy + t.yy*o.yy,
		t.xx*o.dx + t.xy*o.dy + t.dx,
		t.yx*o.dx + t.yy*o.dy + t.dy,
	}
}

func (t affine) apply(x, y float32) (float32, float32) {
	return t.dx + t.xx*x + t.xy*y, t.dy + t.yx*x + t.yy*y
}

func scaleAround(sx, sy, cx, cy float32) affine {
	t := affine{sx, 0, 0, sy, 0, 0}
	if cx != 0 {
		t.dx = (1 - sx) * cx
	}
	if cy != 0 {
		t.dy = (1 - sy) * cy
	}
	return t
}

func rotateAround(radians, cx, cy float32) affine {
	s64, c64 := math.Sincos(float64(radians))
	s, c := float32(s64), float32(c64)
	return affine{c, s, -s, c, (1-c)*cx + s*cy, -s*cx + (1-c)*cy}
}

func tanf(v float32) float32 {
	if v == 0 {
		return 0
	}
	return float32(math.Tan(float64(v)))
}

func skewAround(skewX, skewY, cx, cy float32) affine {
	skewX, skewY = tanf(skewX), tanf(skewY)
	t := affine{1, skewY, skewX, 1, 0, 0}
	if cy != 0 {
		t.dx = -skewX * cy
	}
	if cx != 0 {
		t.dy = -skewY * cx
	}
	return t
}

// box is an axis-aligned rectangle. The zero value is not empty: use
// voidBox for a box with no point.
type box struct{ xmin, ymin, xmax, ymax float32 }

var voidBox = box{0, 0, -1, -1}

func (b box) empty() bool { return b.xmin >= b.xmax || b.ymin >= b.ymax }
func (b box) void() bool  { return b.xmin > b.xmax }

func (b *box) add(x, y float32) {
	if b.void() {
		*b = box{x, y, x, y}
		return
	}
	b.xmin, b.ymin = min(b.xmin, x), min(b.ymin, y)
	b.xmax, b.ymax = max(b.xmax, x), max(b.ymax, y)
}

func (b box) union(o box) box {
	if o.empty() {
		return b
	}
	if b.empty() {
		return o
	}
	return box{min(b.xmin, o.xmin), min(b.ymin, o.ymin), max(b.xmax, o.xmax), max(b.ymax, o.ymax)}
}

func (b box) intersect(o box) box {
	if o.empty() || b.empty() {
		return voidBox
	}
	return box{max(b.xmin, o.xmin), max(b.ymin, o.ymin), min(b.xmax, o.xmax), min(b.ymax, o.ymax)}
}

func (b box) transform(t affine) box {
	if b.void() {
		return b
	}
	out := voidBox
	for _, p := range [4][2]float32{{b.xmin, b.ymin}, {b.xmin, b.ymax}, {b.xmax, b.ymin}, {b.xmax, b.ymax}} {
		out.add(t.apply(p[0], p[1]))
	}
	return out
}

// glyphExtents are the extents of a glyph in font units, from its top left
// corner: height is negative.
type glyphExtents struct{ x, y, w, h int32 }

func (b box) extents() glyphExtents {
	if b.void() {
		return glyphExtents{}
	}
	clamp := func(v float64) int32 {
		return int32(max(math.MinInt32, min(math.MaxInt32, v)))
	}
	x0, y0 := math.Round(float64(b.xmin)), math.Round(float64(b.ymin))
	x1, y1 := math.Round(float64(b.xmax)), math.Round(float64(b.ymax))
	if math.IsInf(x0+y0+x1+y1, 0) || math.IsNaN(x0+y0+x1+y1) {
		return glyphExtents{}
	}
	return glyphExtents{clamp(x0), clamp(y1), clamp(x1 - x0), clamp(y0 - y1)}
}

// colorStop is a resolved stop of a color line.
type colorStop struct {
	offset float32
	color  rgba
}

// colorLine is a color line as stored in the font, resolved by the walker
// when a painter needs its stops.
type colorLine struct {
	extend tables.Extend
	stops  []tables.ColorStop
}

func varLine(l tables.VarColorLine) colorLine {
	stops := make([]tables.ColorStop, len(l.ColorStops))
	for i, s := range l.ColorStops {
		stops[i] = tables.ColorStop{StopOffset: s.StopOffset, PaletteIndex: s.PaletteIndex, Alpha: s.Alpha}
	}
	return colorLine{l.Extend, stops}
}

// colrPainter receives the painting operations of a color glyph, in font
// units with y up.
type colrPainter interface {
	pushTransform(t affine)
	popTransform()
	// fillGlyph paints the outline of a glyph with a color.
	fillGlyph(gid uint16, c rgba)
	pushClipGlyph(gid uint16)
	pushClipRect(xmin, ymin, xmax, ymax float32)
	popClip()
	paintColor(c rgba)
	linearGradient(l colorLine, x0, y0, x1, y1, x2, y2 float32)
	radialGradient(l colorLine, x0, y0, r0, x1, y1, r1 float32)
	sweepGradient(l colorLine, cx, cy, a0, a1 float32)
	pushGroup()
	popGroup(mode tables.CompositeMode)
}

// decycler detects cycles along the current path of a traversal with a
// tortoise that moves at half the speed of the path: a cycle is found when
// a value comes back to the one held by the tortoise.
type decycler struct{ path []uint32 }

func (d *decycler) push() int {
	d.path = append(d.path, 0)
	return len(d.path) - 1
}

func (d *decycler) pop() { d.path = d.path[:len(d.path)-1] }

// visit sets the value of node, the last one pushed, and reports whether it
// does not close a cycle.
func (d *decycler) visit(node int, v uint32) bool {
	d.path[node] = v
	tortoise := (len(d.path) - 1) / 2
	if tortoise == node {
		return true
	}
	return d.path[tortoise] != v
}

// colrWalker paints the color glyphs of a face to a painter.
type colrWalker struct {
	face      *Face
	p         colrPainter
	depthLeft int
	edges     int
	budget    *int64
	local     int64
	glyphs    decycler
	layers    decycler
}

func newCOLRWalker(face *Face, p colrPainter, budget *int64) *colrWalker {
	w := &colrWalker{face: face, p: p, depthLeft: colrMaxDepth, edges: colrMaxEdges, local: colrBudget}
	w.budget = budget
	if w.budget == nil {
		w.budget = &w.local
	}
	return w
}

// color returns a color of the palette, or the foreground for 0xFFFF,
// with its alpha multiplied by alpha.
func (w *colrWalker) color(index uint16, alpha float32) rgba {
	c := rgba{0, 0, 0, 255}
	if index != 0xFFFF {
		c = rgba{}
		if cpal := w.face.GoText.CPAL; len(cpal) > 0 && int(index) < len(cpal[0]) {
			r := cpal[0][index]
			c = rgba{r.Red, r.Green, r.Blue, r.Alpha}
		}
	}
	c.a = uint8(math.Round(float64(float32(c.a) * min(max(alpha, 0), 1))))
	return c
}

// stops resolves the stops of a color line, which costs budget.
func (w *colrWalker) stops(l colorLine) []colorStop {
	out := make([]colorStop, len(l.stops))
	for i, s := range l.stops {
		out[i] = colorStop{f2dot14(s.StopOffset), w.color(s.PaletteIndex, f2dot14(s.Alpha))}
	}
	*w.budget -= 16 * int64(len(out))
	return out
}

func f2dot14(v tables.Coord) float32 { return float32(v) / 16384 }

// v1Paint returns the version 1 paint of a glyph.
func (w *colrWalker) v1Paint(gid uint16) tables.PaintTable {
	p, ok := w.face.GoText.COLR.Search(tables.GlyphID(gid))
	if !ok {
		return nil
	}
	if _, v0 := p.(tables.PaintColrLayersResolved); v0 {
		return nil
	}
	return p
}

// clipBox returns the clip box of a glyph as glyph extents.
func (w *colrWalker) clipBox(gid uint16) (glyphExtents, bool) {
	c, ok := w.face.GoText.COLR.ClipList.Search(tables.GlyphID(gid))
	if !ok {
		return glyphExtents{}, false
	}
	var xmin, ymin, xmax, ymax int16
	switch c := c.(type) {
	case tables.ClipBoxFormat1:
		xmin, ymin, xmax, ymax = c.XMin, c.YMin, c.XMax, c.YMax
	case tables.ClipBoxFormat2:
		xmin, ymin, xmax, ymax = c.XMin, c.YMin, c.XMax, c.YMax
	default:
		return glyphExtents{}, false
	}
	return glyphExtents{int32(xmin), int32(ymax), int32(xmax) - int32(xmin), int32(ymin) - int32(ymax)}, true
}

// paintGlyph paints a color glyph, clipped by its clip box when clip is set.
// It reports whether the glyph has color layers or paints.
func (w *colrWalker) paintGlyph(gid uint16, clip bool) bool {
	colr := w.face.GoText.COLR
	if colr == nil {
		return false
	}
	node := w.glyphs.push()
	defer w.glyphs.pop()
	w.glyphs.visit(node, uint32(gid))

	if paint := w.v1Paint(gid); paint != nil {
		bounded := true
		var ext glyphExtents
		if clip {
			var ok bool
			if ext, ok = w.clipBox(gid); !ok {
				clip, bounded = false, false
				b := &colrBounded{bounded: true}
				newCOLRWalker(w.face, b, nil).paintGlyph(gid, false)
				bounded = b.bounded
			}
		}
		w.p.pushTransform(identity)
		if clip {
			w.p.pushClipRect(float32(ext.x), float32(ext.y+ext.h), float32(ext.x+ext.w), float32(ext.y))
		}
		if bounded {
			w.recurse(paint)
		}
		if clip {
			w.p.popClip()
		}
		w.p.popTransform()
		return true
	}

	p, ok := colr.Search(tables.GlyphID(gid))
	layers, v0 := p.(tables.PaintColrLayersResolved)
	if !ok || !v0 {
		return false
	}
	for _, l := range layers {
		w.p.fillGlyph(uint16(l.GlyphID), w.color(l.PaletteIndex, 1))
	}
	return true
}

func (w *colrWalker) recurse(p tables.PaintTable) {
	if w.depthLeft <= 0 || w.edges <= 0 || *w.budget < 0 {
		return
	}
	w.depthLeft--
	w.edges--
	w.dispatch(p)
	w.depthLeft++
}

// transformed paints p under t.
func (w *colrWalker) transformed(t affine, p tables.PaintTable) {
	w.p.pushTransform(t)
	w.recurse(p)
	w.p.popTransform()
}

const pi = float32(math.Pi)

func (w *colrWalker) dispatch(p tables.PaintTable) {
	switch p := p.(type) {
	case tables.PaintColrLayers:
		node := w.layers.push()
		defer w.layers.pop()
		for i := p.FirstLayerIndex; i < p.FirstLayerIndex+uint32(p.NumLayers); i++ {
			if !w.layers.visit(node, i) {
				return
			}
			layer, err := w.face.GoText.COLR.LayerList.Resolve(tables.PaintColrLayers{NumLayers: 1, FirstLayerIndex: i})
			if err != nil {
				w.recurse(nil)
				continue
			}
			w.recurse(layer[0])
		}
	case tables.PaintSolid:
		w.p.paintColor(w.color(p.PaletteIndex, f2dot14(p.Alpha)))
	case tables.PaintVarSolid:
		w.p.paintColor(w.color(p.PaletteIndex, f2dot14(p.Alpha)))
	case tables.PaintLinearGradient:
		w.p.linearGradient(colorLine{p.ColorLine.Extend, p.ColorLine.ColorStops},
			float32(p.X0), float32(p.Y0), float32(p.X1), float32(p.Y1), float32(p.X2), float32(p.Y2))
	case tables.PaintVarLinearGradient:
		w.p.linearGradient(varLine(p.ColorLine),
			float32(p.X0), float32(p.Y0), float32(p.X1), float32(p.Y1), float32(p.X2), float32(p.Y2))
	case tables.PaintRadialGradient:
		w.p.radialGradient(colorLine{p.ColorLine.Extend, p.ColorLine.ColorStops},
			float32(p.X0), float32(p.Y0), float32(p.Radius0), float32(p.X1), float32(p.Y1), float32(p.Radius1))
	case tables.PaintVarRadialGradient:
		w.p.radialGradient(varLine(p.ColorLine),
			float32(p.X0), float32(p.Y0), float32(p.Radius0), float32(p.X1), float32(p.Y1), float32(p.Radius1))
	case tables.PaintSweepGradient:
		w.p.sweepGradient(colorLine{p.ColorLine.Extend, p.ColorLine.ColorStops}, float32(p.CenterX), float32(p.CenterY),
			(f2dot14(p.StartAngle)+1)*pi, (f2dot14(p.EndAngle)+1)*pi)
	case tables.PaintVarSweepGradient:
		w.p.sweepGradient(varLine(p.ColorLine), float32(p.CenterX), float32(p.CenterY),
			(f2dot14(p.StartAngle)+1)*pi, (f2dot14(p.EndAngle)+1)*pi)
	case tables.PaintGlyph:
		w.paintGlyphPaint(p)
	case tables.PaintColrGlyph:
		w.paintColrGlyph(p.GlyphID)
	case tables.PaintTransform:
		t := p.Transform
		w.transformed(affine{t.Xx, t.Yx, t.Xy, t.Yy, t.Dx, t.Dy}, p.Paint)
	case tables.PaintVarTransform:
		t := p.Transform
		w.transformed(affine{t.Xx, t.Yx, t.Xy, t.Yy, t.Dx, t.Dy}, p.Paint)
	case tables.PaintTranslate:
		w.transformed(affine{1, 0, 0, 1, float32(p.Dx), float32(p.Dy)}, p.Paint)
	case tables.PaintVarTranslate:
		w.transformed(affine{1, 0, 0, 1, float32(p.Dx), float32(p.Dy)}, p.Paint)
	case tables.PaintScale:
		w.transformed(affine{f2dot14(p.ScaleX), 0, 0, f2dot14(p.ScaleY), 0, 0}, p.Paint)
	case tables.PaintVarScale:
		w.transformed(affine{f2dot14(p.ScaleX), 0, 0, f2dot14(p.ScaleY), 0, 0}, p.Paint)
	case tables.PaintScaleAroundCenter:
		w.transformed(scaleAround(f2dot14(p.ScaleX), f2dot14(p.ScaleY), float32(p.CenterX), float32(p.CenterY)), p.Paint)
	case tables.PaintVarScaleAroundCenter:
		w.transformed(scaleAround(f2dot14(p.ScaleX), f2dot14(p.ScaleY), float32(p.CenterX), float32(p.CenterY)), p.Paint)
	case tables.PaintScaleUniform:
		s := f2dot14(p.Scale)
		w.transformed(affine{s, 0, 0, s, 0, 0}, p.Paint)
	case tables.PaintVarScaleUniform:
		s := f2dot14(p.Scale)
		w.transformed(affine{s, 0, 0, s, 0, 0}, p.Paint)
	case tables.PaintScaleUniformAroundCenter:
		s := f2dot14(p.Scale)
		w.transformed(scaleAround(s, s, float32(p.CenterX), float32(p.CenterY)), p.Paint)
	case tables.PaintVarScaleUniformAroundCenter:
		s := f2dot14(p.Scale)
		w.transformed(scaleAround(s, s, float32(p.CenterX), float32(p.CenterY)), p.Paint)
	case tables.PaintRotate:
		w.transformed(rotateAround(f2dot14(p.Angle)*pi, 0, 0), p.Paint)
	case tables.PaintVarRotate:
		w.transformed(rotateAround(f2dot14(p.Angle)*pi, 0, 0), p.Paint)
	case tables.PaintRotateAroundCenter:
		w.transformed(rotateAround(f2dot14(p.Angle)*pi, float32(p.CenterX), float32(p.CenterY)), p.Paint)
	case tables.PaintVarRotateAroundCenter:
		w.transformed(rotateAround(f2dot14(p.Angle)*pi, float32(p.CenterX), float32(p.CenterY)), p.Paint)
	case tables.PaintSkew:
		w.transformed(skewAround(-f2dot14(p.XSkewAngle)*pi, f2dot14(p.YSkewAngle)*pi, 0, 0), p.Paint)
	case tables.PaintVarSkew:
		w.transformed(skewAround(-f2dot14(p.XSkewAngle)*pi, f2dot14(p.YSkewAngle)*pi, 0, 0), p.Paint)
	case tables.PaintSkewAroundCenter:
		w.transformed(skewAround(-f2dot14(p.XSkewAngle)*pi, f2dot14(p.YSkewAngle)*pi, float32(p.CenterX), float32(p.CenterY)), p.Paint)
	case tables.PaintVarSkewAroundCenter:
		w.transformed(skewAround(-f2dot14(p.XSkewAngle)*pi, f2dot14(p.YSkewAngle)*pi, float32(p.CenterX), float32(p.CenterY)), p.Paint)
	case tables.PaintComposite:
		mode := p.CompositeMode
		if mode > tables.CompositeHslLuminosity {
			mode = tables.CompositeClear
		}
		w.p.pushGroup()
		w.recurse(p.BackdropPaint)
		w.p.pushGroup()
		w.recurse(p.SourcePaint)
		w.p.popGroup(mode)
		w.p.popGroup(tables.CompositeSrcOver)
	}
}

// solidColor returns the color of a solid paint.
func (w *colrWalker) solidColor(p tables.PaintTable) (rgba, bool) {
	switch p := p.(type) {
	case tables.PaintSolid:
		return w.color(p.PaletteIndex, f2dot14(p.Alpha)), true
	case tables.PaintVarSolid:
		return w.color(p.PaletteIndex, f2dot14(p.Alpha)), true
	}
	return rgba{}, false
}

func (w *colrWalker) paintGlyphPaint(p tables.PaintGlyph) {
	// The outline and the font are in the same units, so the transforms
	// between them are identities.
	if w.depthLeft > 0 && w.edges > 0 {
		if c, ok := w.solidColor(p.Paint); ok {
			w.edges--
			w.p.pushTransform(identity)
			w.p.fillGlyph(p.GlyphID, c)
			w.p.popTransform()
			return
		}
	}
	w.p.pushTransform(identity)
	w.p.pushClipGlyph(p.GlyphID)
	w.p.pushTransform(identity)
	w.recurse(p.Paint)
	w.p.popTransform()
	w.p.popClip()
	w.p.popTransform()
}

func (w *colrWalker) paintColrGlyph(gid uint16) {
	node := w.glyphs.push()
	defer w.glyphs.pop()
	if !w.glyphs.visit(node, uint32(gid)) {
		return
	}
	w.p.pushTransform(identity)
	w.p.popTransform()
	paint := w.v1Paint(gid)
	ext, clip := w.clipBox(gid)
	if clip {
		w.p.pushClipRect(float32(ext.x), float32(ext.y+ext.h), float32(ext.x+ext.w), float32(ext.y))
	}
	if paint != nil {
		w.recurse(paint)
	}
	if clip {
		w.p.popClip()
	}
}

// outline returns the outline of a glyph.
func (f *Face) outline(gid uint16) []ot.Segment {
	o, ok := f.GoText.GlyphDataOutline(font.GID(gid))
	if !ok {
		return nil
	}
	return o.Segments
}

// outlineBox returns the box of the points of a glyph outline, spending one
// unit of budget per segment.
func (f *Face) outlineBox(gid uint16, budget *int64) box {
	b := voidBox
	for _, s := range f.outline(gid) {
		if *budget--; *budget < 0 {
			break
		}
		for _, p := range s.ArgsSlice() {
			b.add(p.X, p.Y)
		}
	}
	return b
}

// bounds are the extents of what is painted, which may be unbounded.
type bounds struct {
	status int // boundsUnbounded, boundsBounded or boundsEmpty
	box    box
}

const (
	boundsUnbounded = iota
	boundsBounded
	boundsEmpty
)

func boundsOf(b box) bounds {
	if b.empty() {
		return bounds{boundsEmpty, b}
	}
	return bounds{boundsBounded, b}
}

func (b *bounds) union(o bounds) {
	switch {
	case o.status == boundsUnbounded:
		b.status = boundsUnbounded
	case o.status == boundsBounded && b.status == boundsEmpty:
		*b = o
	case o.status == boundsBounded && b.status == boundsBounded:
		b.box = b.box.union(o.box)
	}
}

func (b *bounds) intersect(o bounds) {
	switch {
	case o.status == boundsEmpty:
		b.status = boundsEmpty
	case o.status == boundsBounded && b.status == boundsUnbounded:
		*b = o
	case o.status == boundsBounded && b.status == boundsBounded:
		b.box = b.box.intersect(o.box)
		if b.box.empty() {
			b.status = boundsEmpty
		}
	}
}

// colrExtents is a painter that measures what is painted.
type colrExtents struct {
	face       *Face
	budget     int64
	transforms []affine
	clips      []bounds
	groups     []bounds
}

func newCOLRExtents(face *Face) *colrExtents {
	return &colrExtents{
		face:       face,
		budget:     colrBudget,
		transforms: []affine{identity},
		clips:      []bounds{{status: boundsUnbounded, box: voidBox}},
		groups:     []bounds{{status: boundsEmpty, box: voidBox}},
	}
}

func (e *colrExtents) pushTransform(t affine) {
	e.transforms = append(e.transforms, e.transforms[len(e.transforms)-1].mul(t))
}

func (e *colrExtents) popTransform() {
	if len(e.transforms) > 1 {
		e.transforms = e.transforms[:len(e.transforms)-1]
	}
}

func (e *colrExtents) pushClip(b box) {
	c := boundsOf(b.transform(e.transforms[len(e.transforms)-1]))
	c.intersect(e.clips[len(e.clips)-1])
	e.clips = append(e.clips, c)
}

func (e *colrExtents) fillGlyph(gid uint16, c rgba) {
	e.pushClipGlyph(gid)
	e.paintColor(c)
	e.popClip()
}

func (e *colrExtents) pushClipGlyph(gid uint16) {
	b := voidBox
	if e.budget >= 0 {
		b = e.face.outlineBox(gid, &e.budget)
	}
	e.pushClip(b)
}

func (e *colrExtents) pushClipRect(xmin, ymin, xmax, ymax float32) {
	e.pushClip(box{xmin, ymin, xmax, ymax})
}

func (e *colrExtents) popClip() {
	if len(e.clips) > 1 {
		e.clips = e.clips[:len(e.clips)-1]
	}
}

func (e *colrExtents) paintColor(rgba) {
	e.groups[len(e.groups)-1].union(e.clips[len(e.clips)-1])
}

func (e *colrExtents) linearGradient(colorLine, float32, float32, float32, float32, float32, float32) {
	e.paintColor(rgba{})
}

func (e *colrExtents) radialGradient(colorLine, float32, float32, float32, float32, float32, float32) {
	e.paintColor(rgba{})
}

func (e *colrExtents) sweepGradient(colorLine, float32, float32, float32, float32) {
	e.paintColor(rgba{})
}

func (e *colrExtents) pushGroup() {
	e.groups = append(e.groups, bounds{status: boundsEmpty, box: voidBox})
}

func (e *colrExtents) popGroup(mode tables.CompositeMode) {
	if len(e.groups) < 2 {
		return
	}
	src := e.groups[len(e.groups)-1]
	e.groups = e.groups[:len(e.groups)-1]
	backdrop := &e.groups[len(e.groups)-1]
	switch mode {
	case tables.CompositeClear:
		backdrop.status = boundsEmpty
	case tables.CompositeSrc, tables.CompositeSrcOut:
		*backdrop = src
	case tables.CompositeDest, tables.CompositeDestOut:
	case tables.CompositeSrcIn, tables.CompositeDestIn:
		backdrop.intersect(src)
	default:
		backdrop.union(src)
	}
}

// colrBounded is a painter that finds whether what is painted is bounded
// by clips.
type colrBounded struct {
	bounded bool
	clips   int
	groups  []bool
}

func (b *colrBounded) pushTransform(affine) {}
func (b *colrBounded) popTransform()        {}
func (b *colrBounded) fillGlyph(uint16, rgba) {
}
func (b *colrBounded) pushClipGlyph(uint16)                            { b.clips++ }
func (b *colrBounded) pushClipRect(float32, float32, float32, float32) { b.clips++ }
func (b *colrBounded) popClip() {
	if b.clips > 0 {
		b.clips--
	}
}

func (b *colrBounded) paintColor(rgba) {
	if b.clips == 0 {
		b.bounded = false
	}
}

func (b *colrBounded) linearGradient(colorLine, float32, float32, float32, float32, float32, float32) {
	b.paintColor(rgba{})
}

func (b *colrBounded) radialGradient(colorLine, float32, float32, float32, float32, float32, float32) {
	b.paintColor(rgba{})
}

func (b *colrBounded) sweepGradient(colorLine, float32, float32, float32, float32) {
	b.paintColor(rgba{})
}

func (b *colrBounded) pushGroup() {
	b.groups = append(b.groups, b.bounded)
	b.bounded = true
}

func (b *colrBounded) popGroup(mode tables.CompositeMode) {
	if len(b.groups) == 0 {
		return
	}
	src := b.bounded
	b.bounded = b.groups[len(b.groups)-1]
	b.groups = b.groups[:len(b.groups)-1]
	switch mode {
	case tables.CompositeClear:
		b.bounded = true
	case tables.CompositeSrc, tables.CompositeSrcOut:
		b.bounded = src
	case tables.CompositeDest, tables.CompositeDestOut:
	case tables.CompositeSrcIn, tables.CompositeDestIn:
		b.bounded = b.bounded && src
	default:
		b.bounded = b.bounded || src
	}
}

// glyphExtents returns the extents of a glyph: the clip box of its color
// glyph, or what its paints cover, or the box of its outline.
func (f *Face) colrGlyphExtents(gid uint16) glyphExtents {
	if f.GoText.COLR != nil {
		w := newCOLRWalker(f, nil, nil)
		if ext, ok := w.clipBox(gid); ok {
			return ext
		}
		e := newCOLRExtents(f)
		w.p = e
		w.budget = &e.budget
		if w.paintGlyph(gid, true) {
			return e.groups[len(e.groups)-1].box.extents()
		}
	}
	budget := int64(colrBudget)
	b := f.outlineBox(gid, &budget)
	if b.void() {
		return glyphExtents{}
	}
	return box{float32(math.Floor(float64(b.xmin))), float32(math.Floor(float64(b.ymin))),
		float32(math.Ceil(float64(b.xmax))), float32(math.Ceil(float64(b.ymax)))}.extents()
}
