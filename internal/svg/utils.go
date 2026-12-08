package svg

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// renderError is raised, as a panic, by the helpers when a value cannot be
// used. It is recovered where the document is loaded or drawn, which then
// fails as a whole.
type renderError struct{ msg string }

func (e renderError) Error() string { return e.msg }

func fail(format string, args ...any) {
	panic(renderError{fmt.Sprintf(format, args...)})
}

// square returns x², failing when a finite x has a square too large to be
// represented. The product is rounded on its own, so that it is never fused
// with a following addition or subtraction.
func square(x float64) float64 {
	result := float64(x * x)
	if math.IsInf(result, 0) && !math.IsInf(x, 0) {
		fail("result too large")
	}
	return result
}

// pointError is raised, as a panic, when a list of points ends early. The
// drawing of the current element stops and the document goes on.
type pointError struct{}

// none marks a missing font size or percentage reference.
var none = math.NaN()

// parseFloat parses a decimal number: surrounding
// white space and digit separators are allowed, hexadecimal is not.
func parseFloat(s string) (float64, bool) {
	s = strings.TrimFunc(s, isSpace)
	s = asciiDigits(s)
	if s == "" || strings.ContainsAny(s, "xXpP") {
		return 0, false
	}
	if strings.Contains(s, "_") {
		for i, c := range s {
			if c == '_' && (i == 0 || i == len(s)-1 || !isDigit(s[i-1]) || !isDigit(s[i+1])) {
				return 0, false
			}
		}
		s = strings.ReplaceAll(s, "_", "")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return f, true
		}
		return 0, false
	}
	return f, true
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// asciiDigits replaces the decimal digits of other scripts by ASCII digits,
// as numbers may be written with the digits of any script.
func asciiDigits(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r < utf8.RuneSelf || !unicode.Is(unicode.Nd, r) {
			return r
		}
		// Decimal digits come in runs of ten starting with zero.
		zero := r
		for unicode.Is(unicode.Nd, zero-1) {
			zero--
		}
		return '0' + (r-zero)%10
	}, s)
}

// mustFloat parses a number or fails.
func mustFloat(s string) float64 {
	f, ok := parseFloat(s)
	if !ok {
		fail("could not convert string to float: %q", s)
	}
	return f
}

// normalize gives a canonical version of a list of values: signs split
// numbers, commas and white space become single spaces, and a number with
// a decimal point followed by another one is split.
func normalize(s string) string {
	s = strings.ReplaceAll(s, "E", "e")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c == '+' || c == '-') && (i == 0 || s[i-1] != 'e') {
			b.WriteByte(' ')
		}
		b.WriteByte(c)
	}
	s = b.String()

	b.Reset()
	space := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case ' ', '\n', '\r', '\t', ',':
			space = true
		default:
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteByte(c)
		}
	}
	if space {
		b.WriteByte(' ')
	}
	s = b.String()

	b.Reset()
	for i := 0; i < len(s); {
		if s[i] == '.' {
			j := i + 1
			for j < len(s) && (isDigit(s[j]) || s[j] == '-') {
				j++
			}
			if j > i+1 && j < len(s) && s[j] == '.' {
				b.WriteString(s[i:j])
				b.WriteByte(' ')
				i = j
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return strings.TrimFunc(b.String(), isSpace)
}

// absoluteUnits lists the absolute length units in the order they are
// tried as suffixes.
var absoluteUnits = []string{"px", "pt", "pc", "in", "cm", "mm", "q"}

// size computes a length in pixels from s, resolving units and
// percentages. fontSize and reference may be none when they are not
// available; a value that needs them then fails. Unknown units give 0.
func size(s string, fontSize, reference float64) float64 {
	if s == "" {
		return 0
	}
	if f, ok := parseFloat(s); ok {
		return f
	}

	s, _, _ = strings.Cut(normalize(s), " ")
	switch {
	case strings.HasSuffix(s, "%"):
		if math.IsNaN(reference) {
			fail("percentage without reference: %q", s)
		}
		return mustFloat(s[:len(s)-1]) * reference / 100
	case strings.HasSuffix(s, "rem"):
		return needFontSize(fontSize, s) * mustFloat(s[:len(s)-3])
	case strings.HasSuffix(s, "em"):
		return needFontSize(fontSize, s) * mustFloat(s[:len(s)-2])
	case strings.HasSuffix(s, "ex"):
		// Assume that 1em == 2ex.
		return needFontSize(fontSize, s) * mustFloat(s[:len(s)-2]) / 2
	}
	for _, unit := range absoluteUnits {
		if strings.HasSuffix(s, unit) {
			return mustFloat(s[:len(s)-len(unit)]) * units.LengthsToPixels[unit]
		}
	}
	return 0
}

func needFontSize(fontSize float64, s string) float64 {
	if math.IsNaN(fontSize) {
		fail("font-relative length without font size: %q", s)
	}
	return fontSize
}

// angleUnits lists the angle units in the order they are tried as
// suffixes, longest first.
var angleUnits = []string{"turn", "grad", "rad", "deg"}

// angle computes an angle in radians, in degrees when it has no unit. The
// angle is only used by trigonometric functions, which are not defined for
// infinities.
func angle(s string) float64 {
	s, _, _ = strings.Cut(normalize(s), " ")
	for _, unit := range angleUnits {
		if strings.HasSuffix(s, unit) {
			return finiteAngle(mustFloat(s[:len(s)-len(unit)]) * units.AngleToRadians[unit])
		}
	}
	return finiteAngle(mustFloat(s) * units.AngleToRadians["deg"])
}

func finiteAngle(a float64) float64 {
	if math.IsInf(a, 0) {
		fail("math domain error: angle is infinite")
	}
	return a
}

// alphaValue returns an opacity between 0 and 1 from a number or a
// percentage.
func alphaValue(s string) float64 {
	ratio := 1.0
	s = strings.TrimFunc(s, isSpace)
	if strings.HasSuffix(s, "%") {
		ratio = 100
		s = strings.TrimFunc(s[:len(s)-1], isSpace)
	}
	v := mustFloat(s) / ratio
	r := 0.0
	if v > 0 {
		r = v
	}
	if r < 1 {
		return r
	}
	return 1
}

// clampSlice returns s[i:j] with out-of-range indexes clamped.
func clampSlice(s string, i, j int) string {
	j = min(j, len(s))
	if i >= j {
		return ""
	}
	return s[i:j]
}

// preserveRatio computes the scale and translation that fit a viewBox in a
// width×height viewport, following preserveAspectRatio. viewbox replaces
// the viewBox of the node when given.
func preserveRatio(s *SVG, node *Node, fontSize, width, height float64, viewbox []float64) (scaleX, scaleY, translateX, translateY float64) {
	if len(viewbox) == 0 {
		viewbox = node.Viewbox()
	}
	var viewboxWidth, viewboxHeight float64
	switch {
	case len(viewbox) > 0:
		if len(viewbox) != 4 {
			fail("viewBox must have 4 values, not %d", len(viewbox))
		}
		viewboxWidth, viewboxHeight = viewbox[2], viewbox[3]
	case s.tree == node:
		w, h := s.intrinsicSize(fontSize)
		if w == nil || h == nil {
			return 1, 1, 0, 0
		}
		viewboxWidth, viewboxHeight = *w, *h
	default:
		return 1, 1, 0, 0
	}

	scaleX, scaleY = 1, 1
	if viewboxWidth != 0 {
		scaleX = width / viewboxWidth
	}
	if viewboxHeight != 0 {
		scaleY = height / viewboxHeight
	}

	aspectRatio := []string{"none"}
	if len(viewbox) > 0 {
		aspectRatio = strings.FieldsFunc(node.Get("preserveAspectRatio", "xMidYMid"), isSpace)
		if len(aspectRatio) == 0 {
			fail("empty preserveAspectRatio")
		}
	}
	align := aspectRatio[0]
	var xPosition, yPosition string
	if align == "none" {
		xPosition, yPosition = "min", "min"
	} else {
		scale := nanMin(scaleX, scaleY)
		if len(aspectRatio) > 1 && aspectRatio[1] == "slice" {
			scale = nanMax(scaleX, scaleY)
		}
		scaleX, scaleY = scale, scale
		xPosition = strings.ToLower(clampSlice(align, 1, 4))
		yPosition = strings.ToLower(clampSlice(align, 5, len(align)))
	}

	if node.Tag() == "marker" {
		translateX, translateY = s.point(node.Get("refX", ""), node.Get("refY", "0"), fontSize)
	} else {
		switch xPosition {
		case "mid":
			translateX = (width - viewboxWidth*scaleX) / 2
		case "max":
			translateX = width - viewboxWidth*scaleX
		}
		switch yPosition {
		case "mid":
			translateY += (height - viewboxHeight*scaleY) / 2
		case "max":
			translateY += height - viewboxHeight*scaleY
		}
	}

	if len(viewbox) > 0 {
		translateX -= viewbox[0] * scaleX
		translateY -= viewbox[1] * scaleY
	}
	return scaleX, scaleY, translateX, translateY
}

// parseURL removes the url() notation and the quotes around a URL.
func parseURL(url string) string {
	if strings.HasPrefix(url, "url(") && strings.HasSuffix(url, ")") {
		url = url[4 : len(url)-1]
		if len(url) >= 2 {
			for _, quote := range []byte{'\'', '"'} {
				if url[0] == quote && url[len(url)-1] == quote {
					url = url[1 : len(url)-1]
					break
				}
			}
		}
	}
	return url
}

// fragment returns the fragment of a URL, possibly in url() notation.
func fragment(url string) string {
	_, f, _ := strings.Cut(parseURL(url), "#")
	return f
}

// resolveURL resolves a URL found in a document against baseURL. Relative
// URLs are kept when there is no base.
func resolveURL(url, baseURL string) string {
	resolved, _ := html.ParseURL(nil, url, baseURL, true) // relative URLs are kept: nothing is logged
	return resolved
}

// color parses a color, black when it is invalid.
func color(s string) syntax.Color {
	if c, ok := syntax.ParseColorString(s); ok {
		return c
	}
	c, _ := syntax.ParseColorString("black")
	return c
}

var transformPattern = regexp.MustCompile(`(\w+) ?\( ?(.*?) ?\)`)

// transform returns the matrix of a transform attribute, around the given
// transform-origin.
func transform(transformString, transformOrigin string, fontSize, diagonal float64) matrix.Matrix {
	var originX, originY float64
	if sizes := strings.Fields(normalize(transformOrigin)); len(sizes) == 2 {
		originX, originY = size(sizes[0], none, none), size(sizes[1], none, none)
	}
	m := matrix.New(1, 0, 0, 1, originX, originY)

	pop := func(values *[]string) string {
		if len(*values) == 0 {
			fail("pop from empty list")
		}
		v := (*values)[0]
		*values = (*values)[1:]
		return v
	}
	sizes := func(values []string) []float64 {
		out := make([]float64, len(values))
		for i, v := range values {
			out[i] = size(v, fontSize, diagonal)
		}
		return out
	}
	popSize := func(values *[]float64) float64 {
		if len(*values) == 0 {
			fail("pop from empty list")
		}
		v := (*values)[0]
		*values = (*values)[1:]
		return v
	}

	for _, t := range transformPattern.FindAllStringSubmatch(normalize(transformString), -1) {
		kind := t[1]
		var values []string
		for _, v := range strings.Split(t[2], " ") {
			if v != "" {
				values = append(values, v)
			}
		}
		switch {
		case kind == "matrix":
			v := sizes(values)
			if len(v) > 6 {
				fail("matrix takes at most 6 values")
			}
			args := []float64{1, 0, 0, 1, 0, 0}
			copy(args, v)
			m = matrix.New(args[0], args[1], args[2], args[3], args[4], args[5]).Mul(m)
		case kind == "rotate":
			if len(values) == 0 {
				fail("rotate without angle")
			}
			var rx, ry float64
			if len(values) == 3 {
				rx = size(values[1], fontSize, diagonal)
				ry = size(values[2], fontSize, diagonal)
				m = matrix.New(1, 0, 0, 1, rx, ry).Mul(m)
			}
			r := angle(values[0])
			cos, sin := math.Cos(r), math.Sin(r)
			m = matrix.New(cos, sin, -sin, cos, 0, 0).Mul(m)
			if len(values) == 3 {
				m = matrix.New(1, 0, 0, 1, -rx, -ry).Mul(m)
			}
		case strings.HasPrefix(kind, "skew"):
			if len(values) == 1 {
				values = append(values, "0")
			}
			if kind == "skewX" || kind == "skew" {
				m = matrix.New(1, 0, math.Tan(angle(pop(&values))), 1, 0, 0).Mul(m)
			}
			if kind == "skewY" || kind == "skew" {
				m = matrix.New(1, math.Tan(angle(pop(&values))), 0, 1, 0, 0).Mul(m)
			}
		case strings.HasPrefix(kind, "translate"):
			v := sizes(values)
			if len(v) == 1 {
				v = append(v, 0)
			}
			if kind == "translateX" || kind == "translate" {
				m = matrix.New(1, 0, 0, 1, popSize(&v), 0).Mul(m)
			}
			if kind == "translateY" || kind == "translate" {
				m = matrix.New(1, 0, 0, 1, 0, popSize(&v)).Mul(m)
			}
		case strings.HasPrefix(kind, "scale"):
			v := sizes(values)
			if len(v) == 1 {
				v = append(v, v[0])
			}
			if kind == "scaleX" || kind == "scale" {
				m = matrix.New(popSize(&v), 0, 0, 1, 0, 0).Mul(m)
			}
			if kind == "scaleY" || kind == "scale" {
				m = matrix.New(1, 0, 0, popSize(&v), 0, 0).Mul(m)
			}
		}
	}
	return matrix.New(1, 0, 0, 1, -originX, -originY).Mul(m)
}

// point pops the first two size values of a list. It stops the drawing of
// the element, with a pointError, when there is no second value.
func point(s *SVG, str string, fontSize float64) (x, y float64, rest string) {
	i := strings.IndexByte(str, ' ')
	if i < 0 {
		panic(pointError{})
	}
	xs, tail := str[:i], str[i+1:]
	ys, rest := tail, ""
	if j := strings.IndexByte(tail, ' '); j >= 0 {
		ys, rest = tail[:j], tail[j+1:]
	}
	x, y = s.point(xs, ys, fontSize)
	return x, y, rest
}
