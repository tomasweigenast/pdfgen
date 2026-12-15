package stream

import (
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// Options configure a page stream.
type Options struct {
	// PageRectangle is the page box in CSS pixels: x, y, width, height.
	PageRectangle [4]float64
	// ColorSpace is the color space of transparency groups and shadings:
	// a name such as /DeviceCMYK or an [/ICCBased ref] array. Nil means
	// /DeviceRGB.
	ColorSpace writer.Object
	// ColorProfiles holds the names ("--profile") of the custom color
	// spaces defined in the /ColorSpace resource.
	ColorProfiles map[string]bool
	// Compress selects Flate for the stream data.
	Compress bool
	// Tags records the marked-content sequences of a tagged page; nil
	// draws untagged content.
	Tags *Tags
	// Logger receives the warnings about the drawing; nil means
	// logging.Logger.
	Logger *slog.Logger
}

type colorState struct {
	space  string
	coords []float64
}

func (c *colorState) equal(space string, coords []float64) bool {
	return c != nil && c.space == space && slices.Equal(c.coords, coords)
}

type fontState struct {
	name string
	size float64
}

// Stream is a content stream with the state needed to avoid redundant
// operators: the current color, alpha and font, and the transformation matrix
// stack. Form XObjects and patterns are streams too, created with
// [Stream.AddGroup] and [Stream.AddPattern].
type Stream struct {
	Content

	// tjElements is the scratch space of ShowRun.
	tjElements []fonts.TJElement

	// PageRectangle is the page box in CSS pixels: x, y, width, height.
	PageRectangle [4]float64

	opts  Options
	res   *Resources
	extra *writer.Dict
	id    string

	color, strokeColor *colorState
	alpha, strokeAlpha string
	font, oldFont      *fontState
	byteCodes          bool // the font selected shows one byte per glyph
	ctmStack           []matrix.Matrix
	compress           bool
	// toPage maps the default space of the stream to the default space of
	// the page: identity for a page, and the transform in effect where it is
	// painted for a form or a pattern.
	toPage matrix.Matrix

	// emojis are the color glyphs shown since they were last taken, and
	// lineAdvance is the advance in px of the glyphs shown by ShowLine so
	// far.
	emojis      []Emoji
	lineAdvance float64

	// budget counts the drawn nodes of vector images of a stream without
	// resources.
	budget *drawBudget

	// depth is the number of groups and patterns the stream is nested in.
	depth int
	// repeats is how many times readers paint the stream, at most, each
	// time they paint its page, 0 standing for 1. See [Stream.Repeats].
	repeats float64
	// ref is the object of a group or pattern once it is embedded.
	ref writer.Ref

	// pageSpace maps the space where PageRectangle is given to the default
	// space of the page, once SetPageSpace was called; nil before.
	pageSpace *matrix.Matrix
}

// New returns an empty stream that registers its resources in res.
func New(res *Resources, opts Options) *Stream {
	s := &Stream{
		PageRectangle: opts.PageRectangle,
		opts:          opts,
		res:           res,
		extra:         writer.NewDict(),
		ctmStack:      []matrix.Matrix{matrix.Identity},
		toPage:        matrix.Identity,
		compress:      opts.Compress,
	}
	s.Content.Compress = opts.Compress
	return s
}

// Logger returns the logger of the options of s, nil for logging.Logger.
func (s *Stream) Logger() *slog.Logger { return s.opts.Logger }

// Clone returns an empty stream with the same resources and options as s.
func (s *Stream) Clone() *Stream { return s.cloneWith(s.res, writer.NewDict()) }

func (s *Stream) cloneWith(res *Resources, extra *writer.Dict) *Stream {
	c := New(res, s.opts)
	c.extra = extra
	return c
}

// ID returns the name under which a form XObject or pattern was registered.
func (s *Stream) ID() string { return s.id }

// Object returns the stream as a PDF stream object. It is meant for the
// content stream of a page; groups and patterns are written by
// [Resources.Embed].
func (s *Stream) Object() *writer.Stream {
	compress := s.compress
	return &writer.Stream{Dict: s.extra.Clone(), Data: s.Bytes(), Compress: &compress}
}

// CTM returns the current transformation matrix.
func (s *Stream) CTM() matrix.Matrix { return s.ctmStack[len(s.ctmStack)-1] }

// PageMatrix returns the transform from the user space of s to the default
// space of the page: the CTM, followed by the transforms in effect where a
// form is drawn or by the matrix of a pattern. A form is assumed to be drawn
// in the state where it was created, as groups are.
func (s *Stream) PageMatrix() matrix.Matrix { return s.CTM().Mul(s.toPage) }

// PushState saves the graphics state.
func (s *Stream) PushState() {
	s.Content.PushState()
	s.ctmStack = append(s.ctmStack, s.CTM())
}

// PopState restores the graphics state. A "q" with nothing after it is
// removed instead of emitting an empty "q Q" pair. Without a saved state it
// does nothing, as a "Q" with no "q" is an error to readers.
func (s *Stream) PopState() {
	if len(s.ctmStack) == 1 {
		return
	}
	if s.lastIs("q") {
		s.dropLast()
	} else {
		s.Content.PopState()
	}
	s.color, s.strokeColor = nil, nil
	s.alpha, s.strokeAlpha = "", ""
	s.font = nil
	s.ctmStack = s.ctmStack[:len(s.ctmStack)-1]
}

// Transform concatenates a matrix to the current transformation matrix.
func (s *Stream) Transform(a, b, c, d, e, f float64) {
	s.SetMatrix(a, b, c, d, e, f)
	s.ctmStack[len(s.ctmStack)-1] = matrix.New(a, b, c, d, e, f).Mul(s.CTM())
}

// BeginText begins a text object. Directly after an ET the two are merged,
// so consecutive runs share one text object and keep their font.
func (s *Stream) BeginText() {
	if s.lastIs("ET") {
		s.font = s.oldFont
		s.dropLast()
		return
	}
	s.Content.BeginText()
}

// EndText ends a text object.
func (s *Stream) EndText() {
	s.oldFont, s.font = s.font, nil
	s.Content.EndText()
}

// SetFontSize selects the named font resource and size, unless already
// selected.
func (s *Stream) SetFontSize(font string, size float64) {
	if s.font != nil && *s.font == (fontState{font, size}) {
		return
	}
	s.font = &fontState{font, size}
	s.byteCodes = false
	s.Content.SetFontSize(font, size)
}

// AddFont returns the document font that embeds face, registering it on first
// use. The font is selected with [Stream.SetFont].
func (s *Stream) AddFont(face *textfonts.Face) *fonts.Font {
	return s.res.registry().Add(face)
}

// SetFont selects font at size, in CSS pixels, unless already selected. The
// resource is named after the font hash. Bitmap fonts are shown at size 1,
// a unit per pixel of their glyphs.
func (s *Stream) SetFont(font *fonts.Font, size float64) {
	if font.Bitmap() {
		size = 1
	}
	s.SetFontSize(font.Hash, size)
	s.byteCodes = font.Bitmap()
}

// ShowGlyphs shows glyphs by CID with their adjustments (TJ). Nothing is
// emitted for an empty list.
func (s *Stream) ShowGlyphs(glyphs []fonts.TJElement) {
	if len(glyphs) == 0 {
		return
	}
	// The array is written straight into the content, as ShowText writes
	// it, without a copy of its own.
	s.begin()
	s.buf = append(s.buf, '[')
	if s.byteCodes {
		s.buf = fonts.AppendTJBytes(s.buf, glyphs)
	} else {
		s.buf = fonts.AppendTJ(s.buf, glyphs)
	}
	s.buf = append(s.buf, "] TJ"...)
}

// SetColor sets the fill or stroke color and the matching alpha.
func (s *Stream) SetColor(c syntax.Color, stroke bool) {
	s.SetAlpha(c.Alpha, stroke, nil)

	current := &s.color
	if stroke {
		current = &s.strokeColor
	}
	if (*current).equal(c.Space, c.Coordinates) {
		return
	}
	*current = &colorState{c.Space, slices.Clone(c.Coordinates)}

	switch {
	case c.Space == syntax.SRGB || c.Space == syntax.HSL || c.Space == syntax.HWB:
		rgb, _ := c.To(syntax.SRGB)
		s.SetColorRGB(rgb.Coordinates[0], rgb.Coordinates[1], rgb.Coordinates[2], stroke)
	case c.Space == syntax.XYZD65 || c.Space == syntax.Oklab || c.Space == syntax.Oklch:
		s.setLab("lab-d65", c, stroke)
	case c.Space == syntax.XYZD50 || c.Space == syntax.Lab || c.Space == syntax.LCH:
		s.setLab("lab-d50", c, stroke)
	case c.Space == syntax.DeviceCMYK:
		s.SetColorSpace("DeviceCMYK", stroke)
		s.SetColorSpecial("", stroke, c.Coordinates...)
	case strings.HasPrefix(c.Space, "--") && s.opts.ColorProfiles[c.Space]:
		s.SetColorSpace(c.Space, stroke)
		s.SetColorSpecial("", stroke, c.Coordinates...)
	default:
		logging.Warnf(s.opts.Logger, "Unsupported color space %s, use sRGB instead", c.Space)
		var rgb [3]float64
		copy(rgb[:], c.Coordinates)
		s.SetColorRGB(rgb[0], rgb[1], rgb[2], stroke)
	}
}

// setLab selects a Lab color space and sets the color in it. The
// coordinates are always taken from the Lab conversion of c.
func (s *Stream) setLab(space string, c syntax.Color, stroke bool) {
	s.SetColorSpace(space, stroke)
	lab, _ := c.To(syntax.Lab)
	s.SetColorSpecial("", stroke, lab.Coordinates...)
}

// SetState registers an ExtGState dictionary under the next free "s<N>" name
// and applies it.
func (s *Stream) SetState(state *writer.Dict) { s.setState(&extGState{dict: state}) }

func (s *Stream) setState(g *extGState) {
	name := "s" + strconv.Itoa(s.res.extGState.len())
	s.res.extGState.set(name, g)
	s.SetGraphicsState(name)
}

// SetAlpha sets the stroke alpha when stroke is set and the fill alpha when
// fill is true; a nil fill means "unless stroking". The states are named
// after the alpha and shared by every use.
func (s *Stream) SetAlpha(alpha float64, stroke bool, fill *bool) {
	doFill := !stroke
	if fill != nil {
		doFill = *fill
	}
	repr := pyFloat(alpha)

	if stroke {
		key := "A" + repr
		if key != s.strokeAlpha {
			s.strokeAlpha = key
			s.useAlphaState(key, "CA", alpha)
		}
	}
	if doFill {
		key := "a" + repr
		if key != s.alpha {
			s.alpha = key
			s.useAlphaState(key, "ca", alpha)
		}
	}
}

func (s *Stream) useAlphaState(key, param string, alpha float64) {
	if !s.res.extGState.has(key) {
		shared := s.res.sharedAlphaStates()
		g := shared[key]
		if g == nil {
			g = &extGState{dict: writer.NewDict(param, alpha)}
			shared[key] = g
		}
		s.res.extGState.set(key, g)
	}
	s.SetGraphicsState(key)
}

// SetAlphaState applies a soft mask built from a new transparency group
// covering the given box, and returns the group so the caller can draw the
// mask into it. mode is "luminosity" or "alpha".
func (s *Stream) SetAlphaState(x, y, width, height float64, mode string) *Stream {
	group := s.AddGroup(x, y, width, height)
	s.applyMaskState(group, capitalize(mode))
	return group
}

// addMaskState registers a graphics state whose soft mask is group, in mode
// "Luminosity" or "Alpha", and returns its name. The state also resets the
// fill alpha to 1.
func (s *Stream) addMaskState(group *Stream, mode string) string {
	name := "s" + strconv.Itoa(s.res.extGState.len())
	s.res.extGState.set(name, &extGState{
		dict: writer.NewDict(
			"Type", writer.Name("ExtGState"),
			"SMask", writer.Null{},
			"ca", 1,
			"AIS", false,
		),
		maskGroup: group,
		maskMode:  mode,
	})
	return name
}

// applyMaskState sets group as the soft mask of the graphics state, in mode
// "Luminosity" or "Alpha".
func (s *Stream) applyMaskState(group *Stream, mode string) {
	s.SetGraphicsState(s.addMaskState(group, mode))
}

// SetBlendMode sets the blend mode of subsequent painting.
func (s *Stream) SetBlendMode(mode string) {
	s.SetState(writer.NewDict("Type", writer.Name("ExtGState"), "BM", writer.Name(mode)))
}

// AddGroup creates a form XObject with a transparency group (ISO 32000-1
// §11.6.6) covering the given box, registers it and returns its stream.
func (s *Stream) AddGroup(x, y, width, height float64) *Stream {
	res := s.res.child()
	extra := writer.NewDict(
		"Type", writer.Name("XObject"),
		"Subtype", writer.Name("Form"),
		"BBox", writer.Array{writer.Real(x), writer.Real(y), writer.Real(x + width), writer.Real(y + height)},
		"Resources", writer.Null{},
		"Group", writer.NewDict(
			"Type", writer.Name("Group"),
			"S", writer.Name("Transparency"),
			"I", true,
			"CS", s.defaultColorSpace(),
		),
	)
	group := s.cloneWith(res, extra)
	group.toPage = s.PageMatrix()
	group.depth = s.depth + 1
	group.repeats = s.repeats
	group.pageSpace = s.pageSpace
	group.id = "x" + strconv.Itoa(s.res.xObject.len())
	s.res.xObject.set(group.id, group)
	return group
}

// SetPageSpace records the current user space as the one where
// PageRectangle is given, for PageBounds and for the groups and patterns
// created afterwards.
func (s *Stream) SetPageSpace() {
	m := s.PageMatrix()
	s.pageSpace = &m
}

// PageBounds returns the box, in the current user space, that holds the page
// rectangle: the bounds of a group that can hold anything visible on the
// page. It is PageRectangle before SetPageSpace is called, or when the
// current space cannot be inverted.
func (s *Stream) PageBounds() (x, y, width, height float64) {
	r := s.PageRectangle
	if s.pageSpace == nil {
		return r[0], r[1], r[2], r[3]
	}
	inverse, ok := s.PageMatrix().Invert()
	if !ok {
		return r[0], r[1], r[2], r[3]
	}
	m := s.pageSpace.Mul(inverse)
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, corner := range [4][2]float64{{r[0], r[1]}, {r[0] + r[2], r[1]}, {r[0], r[1] + r[3]}, {r[0] + r[2], r[1] + r[3]}} {
		px, py := m.TransformPoint(corner[0], corner[1])
		minX, maxX = math.Min(minX, px), math.Max(maxX, px)
		minY, maxY = math.Min(minY, py), math.Max(maxY, py)
	}
	if !(maxX-minX <= math.MaxFloat64 && maxY-minY <= math.MaxFloat64) {
		return r[0], r[1], r[2], r[3]
	}
	return minX, minY, maxX - minX, maxY - minY
}

// Ref returns the object that a group or pattern was written as by
// [Resources.Embed], or the zero reference before.
func (s *Stream) Ref() writer.Ref { return s.ref }

// Repeats returns how many times readers paint s, at most, each time they
// paint its page: the product of the factors given to [Stream.Repeat] by
// the streams s is made in. Readers do not keep the result of a form: an
// effect that paints its input n times, such as a blur, makes everything
// drawn in that input n times slower to show.
func (s *Stream) Repeats() float64 { return max(1, s.repeats) }

// Repeat records that s is painted n times for each time the stream it was
// made in is, for the groups made in it afterwards too.
func (s *Stream) Repeat(n float64) { s.repeats = s.Repeats() * max(1, n) }

// MaxRepeats bounds [Stream.Repeats] for what effects draw: an effect that
// would make its input painted more times is drawn in a cheaper way, or
// left out.
const MaxRepeats = 1 << 14

// Depth returns the number of groups and patterns s is nested in: 0 for a
// page.
func (s *Stream) Depth() int { return s.depth }

// SetBBox changes the bounding box of a form XObject or pattern, for groups
// whose extent is only known once they are drawn.
func (s *Stream) SetBBox(x1, y1, x2, y2 float64) {
	s.extra.Set("BBox", writer.Array{writer.Real(x1), writer.Real(y1), writer.Real(x2), writer.Real(y2)})
}

// AddPattern creates a colored tiling pattern (ISO 32000-1 §8.7.3) whose
// cell is the given box, repeated every repeatWidth by repeatHeight, and
// returns its stream.
func (s *Stream) AddPattern(x, y, width, height, repeatWidth, repeatHeight float64, m matrix.Matrix) *Stream {
	a, b, c, d, e, f := m.Values()
	res := s.res.child()
	extra := writer.NewDict(
		"Type", writer.Name("Pattern"),
		"PatternType", 1,
		"BBox", writer.Array{writer.Real(x), writer.Real(y), writer.Real(x + width), writer.Real(y + height)},
		"XStep", writer.Real(repeatWidth),
		"YStep", writer.Real(repeatHeight),
		"TilingType", 1,
		"PaintType", 1,
		"Matrix", writer.Array{writer.Real(a), writer.Real(b), writer.Real(c), writer.Real(d), writer.Real(e), writer.Real(f)},
		"Resources", writer.Null{},
	)
	pattern := s.cloneWith(res, extra)
	// The matrix of a pattern maps it to the default space of the stream
	// that paints with it (ISO 32000-1 §8.7.2).
	pattern.toPage = m.Mul(s.toPage)
	pattern.depth = s.depth + 1
	pattern.repeats = s.repeats
	pattern.pageSpace = s.pageSpace
	pattern.id = "p" + strconv.Itoa(s.res.pattern.len())
	s.res.pattern.set(pattern.id, pattern)
	return pattern
}

// AddShading registers a shading dictionary (ISO 32000-1 §8.7.4.3) and
// returns its name for [Content.PaintShading] or a shading pattern. An empty
// colorSpace uses the default color space; extend extends the shading beyond
// both ends of its domain.
func (s *Stream) AddShading(shadingType int, domain, coords []float64, extend bool, fn Function, colorSpace string) string {
	cs := s.defaultColorSpace()
	if colorSpace != "" {
		cs = writer.Name(colorSpace)
	}
	shading := writer.NewDict(
		"ShadingType", shadingType,
		"ColorSpace", cs,
		"Domain", reals(domain),
		"Coords", reals(coords),
		"Function", fn,
	)
	if extend {
		shading.Set("Extend", writer.Array{writer.Bool(true), writer.Bool(true)})
	}
	name := "s" + strconv.Itoa(s.res.shading.len())
	s.res.shading.set(name, shading)
	return name
}

func (s *Stream) defaultColorSpace() writer.Object {
	if s.opts.ColorSpace != nil {
		return s.opts.ColorSpace
	}
	return writer.Name("DeviceRGB")
}

// Function is a PDF function object, as built by [InterpolationFunction] and
// [StitchingFunction].
type Function = writer.Object

// InterpolationFunction returns an exponential interpolation function
// (type 2, ISO 32000-1 §7.10.3).
func InterpolationFunction(domain, c0, c1 []float64, n float64) Function {
	return writer.NewDict(
		"FunctionType", 2,
		"Domain", reals(domain),
		"C0", reals(c0),
		"C1", reals(c1),
		"N", n,
	)
}

// StitchingFunction returns a stitching function (type 3, ISO 32000-1
// §7.10.4) that joins subFunctions over the intervals set by bounds.
func StitchingFunction(domain, encode, bounds []float64, subFunctions []Function) Function {
	return writer.NewDict(
		"FunctionType", 3,
		"Domain", reals(domain),
		"Encode", reals(encode),
		"Bounds", reals(bounds),
		"Functions", writer.Array(subFunctions),
	)
}

func reals(v []float64) writer.Array {
	a := make(writer.Array, len(v))
	for i, f := range v {
		a[i] = writer.Real(f)
	}
	return a
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

// pyFloat formats f as the shortest decimal that reads back to f, always
// with a fractional part or an exponent ("1.0", "0.5", "1e-05"), so that
// resource names stay stable across runs.
func pyFloat(f float64) string {
	if f == 0 || (math.Abs(f) >= 1e-4 && math.Abs(f) < 1e16) {
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	return strconv.FormatFloat(f, 'e', -1, 64)
}
