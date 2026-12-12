package syntax

import "math"

// Limits on color-mix(), which keep hostile values cheap to parse.
const (
	// MaxColorMixDepth is how many color-mix() functions can be nested.
	MaxColorMixDepth = 8
	// maxColorMixItems is how many colors one color-mix() can combine.
	maxColorMixItems = 16
)

// ParseColorCurrent parses a color like ParseColor, and also accepts
// color-mix() functions that use currentcolor, which stands for current. used
// tells whether the result depends on current. ParseColor reports false for
// those functions.
func ParseColorCurrent(token Node, current Color, colorSchemes ...string) (c Color, used, ok bool) {
	p := colorParser{scheme: schemeOf(colorSchemes), current: &current}
	c, ok = p.parse(token, 0)
	return c, p.used, ok
}

// colorParser parses the colors nested in color functions of Level 5.
type colorParser struct {
	scheme  string
	current *Color
	used    bool
}

func schemeOf(colorSchemes []string) string {
	if !(len(colorSchemes) == 1 && colorSchemes[0] == "normal") {
		for _, s := range colorSchemes {
			if ColorSchemes[s] {
				return s
			}
		}
	}
	return "light"
}

// parse parses a color, with color-mix() nested depth times.
func (p *colorParser) parse(token Node, depth int) (Color, bool) {
	if fn, ok := token.(*FunctionBlock); ok && fn.LowerName == "color-mix" {
		return p.parseMix(fn, depth+1)
	}
	if id, ok := token.(*IdentToken); ok && id.LowerValue == CurrentColor {
		if p.current == nil || depth == 0 {
			return Color{Space: CurrentColor, Alpha: 1}, true
		}
		p.used = true
		return *p.current, true
	}
	return ParseColor(token, p.scheme)
}

// mixSpace describes an interpolation space of color-mix().
type mixSpace struct {
	// polar tells that the third coordinate is a hue.
	polar bool
	// hue is the index of the hue.
	hue int
}

var mixSpaces = map[string]mixSpace{
	SRGB:       {hue: -1},
	SRGBLinear: {hue: -1},
	Oklab:      {hue: -1},
	Oklch:      {polar: true, hue: 2},
}

type mixItem struct {
	color   Color
	percent float64 // NaN when omitted
}

// parseMix parses color-mix() (CSS Color 5 §3): the interpolation space with
// an optional hue method, then at least two colors with optional percentages.
func (p *colorParser) parseMix(fn *FunctionBlock, depth int) (Color, bool) {
	if depth > MaxColorMixDepth {
		return Color{}, false
	}
	tokens := significant(fn.Arguments)
	var groups [][]Node
	start := 0
	for i, t := range tokens {
		if IsLiteral(t, ",") {
			groups = append(groups, tokens[start:i])
			start = i + 1
		}
	}
	groups = append(groups, tokens[start:])
	if len(groups) < 3 || len(groups)-1 > maxColorMixItems {
		return Color{}, false
	}

	space, method, ok := parseMixMethod(groups[0])
	if !ok {
		return Color{}, false
	}
	var items []mixItem
	for _, g := range groups[1:] {
		item, ok := p.parseMixItem(g, depth)
		if !ok {
			return Color{}, false
		}
		items = append(items, item)
	}

	weights, alphaScale, ok := normalizePercentages(items)
	if !ok {
		return Color{}, false
	}
	return mix(items, weights, alphaScale, space, method)
}

// parseMixMethod parses "in <space> [<method> hue]".
func parseMixMethod(tokens []Node) (space, method string, ok bool) {
	if len(tokens) != 2 && len(tokens) != 4 {
		return "", "", false
	}
	if in, isIdent := tokens[0].(*IdentToken); !isIdent || in.LowerValue != "in" {
		return "", "", false
	}
	id, isIdent := tokens[1].(*IdentToken)
	if !isIdent {
		return "", "", false
	}
	info, supported := mixSpaces[id.LowerValue]
	if !supported {
		return "", "", false
	}
	method = "shorter"
	if len(tokens) == 4 {
		m, isIdent := tokens[2].(*IdentToken)
		hue, isHue := tokens[3].(*IdentToken)
		if !isIdent || !isHue || hue.LowerValue != "hue" || !info.polar {
			return "", "", false
		}
		switch m.LowerValue {
		case "shorter", "longer", "increasing", "decreasing":
			method = m.LowerValue
		default:
			return "", "", false
		}
	}
	return id.LowerValue, method, true
}

// parseMixItem parses a color and a percentage in [0, 100], in any order.
func (p *colorParser) parseMixItem(tokens []Node, depth int) (mixItem, bool) {
	item := mixItem{percent: math.NaN()}
	var colorToken Node
	switch len(tokens) {
	case 1:
		colorToken = tokens[0]
	case 2:
		if pct, isPct := tokens[0].(*PercentageToken); isPct {
			item.percent, colorToken = pct.Value, tokens[1]
		} else if pct, isPct := tokens[1].(*PercentageToken); isPct {
			item.percent, colorToken = pct.Value, tokens[0]
		} else {
			return mixItem{}, false
		}
		if item.percent < 0 || item.percent > 100 {
			return mixItem{}, false
		}
	default:
		return mixItem{}, false
	}
	c, ok := p.parse(colorToken, depth)
	if !ok || c.IsCurrentColor() {
		return mixItem{}, false
	}
	item.color = c
	return item, true
}

// normalizePercentages gives the weights of the colors, which add up to 1,
// and the factor of the alpha of the result (CSS Color 5 §3.1): omitted
// percentages share what the others leave out of 100%, percentages adding up
// to more than 100% are scaled down and those adding up to less make the
// result transparent in proportion. A sum of zero is invalid.
func normalizePercentages(items []mixItem) (weights []float64, alphaScale float64, ok bool) {
	given, omitted := 0.0, 0
	for _, it := range items {
		if math.IsNaN(it.percent) {
			omitted++
		} else {
			given += it.percent
		}
	}
	weights = make([]float64, len(items))
	for i, it := range items {
		switch {
		case !math.IsNaN(it.percent):
			weights[i] = it.percent
		case omitted > 0:
			weights[i] = math.Max(0, 100-given) / float64(omitted)
		}
	}
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	if !(sum > 0) {
		return nil, 0, false
	}
	alphaScale = 1
	if sum < 100 {
		alphaScale = sum / 100
	}
	for i := range weights {
		weights[i] /= sum
	}
	return weights, alphaScale, true
}

// mix interpolates the colors in space with premultiplied alpha (CSS Color 4
// §12) and converts the result to sRGB, clipped to the gamut.
func mix(items []mixItem, weights []float64, alphaScale float64, space, method string) (Color, bool) {
	info := mixSpaces[space]
	type sample struct {
		coords [3]float64 // NaN for missing components
		alpha  float64
	}
	samples := make([]sample, len(items))
	fallbackAlpha := math.NaN()
	for i, it := range items {
		coords, ok := convertForMix(it.color, space)
		if !ok {
			return Color{}, false
		}
		samples[i] = sample{coords, it.color.Alpha}
		if math.IsNaN(fallbackAlpha) && !math.IsNaN(it.color.Alpha) {
			fallbackAlpha = it.color.Alpha
		}
	}
	if math.IsNaN(fallbackAlpha) {
		fallbackAlpha = 0
	}
	for i := range samples {
		if math.IsNaN(samples[i].alpha) {
			samples[i].alpha = fallbackAlpha
		}
	}

	// A missing component takes the value of the first color that has it.
	var result [3]float64
	var alpha float64
	for ch := 0; ch < 3; ch++ {
		fallback := math.NaN()
		for _, s := range samples {
			if !math.IsNaN(s.coords[ch]) {
				fallback = s.coords[ch]
				break
			}
		}
		if math.IsNaN(fallback) {
			fallback = 0
		}
		values := make([]float64, len(samples))
		for i, s := range samples {
			values[i] = s.coords[ch]
			if math.IsNaN(values[i]) {
				values[i] = fallback
			}
		}
		if ch == info.hue {
			fixHues(values, method)
		}
		for i, s := range samples {
			if ch == info.hue {
				result[ch] += weights[i] * values[i]
			} else {
				result[ch] += weights[i] * s.alpha * values[i]
			}
		}
	}
	for i, s := range samples {
		alpha += weights[i] * s.alpha
	}
	if alpha != 0 {
		for ch := 0; ch < 3; ch++ {
			if ch != info.hue {
				result[ch] /= alpha
			}
		}
	}
	if info.polar {
		result[info.hue] = pyMod(result[info.hue], 360)
	}

	srgb, ok := mixedToSRGB(result, space)
	if !ok {
		return Color{}, false
	}
	for i, v := range srgb {
		srgb[i] = math.Max(0, math.Min(1, v))
	}
	return NewColor(SRGB, srgb[:], alpha*alphaScale), true
}

// fixHues adjusts the hues, in degrees, for the interpolation method (CSS
// Color 4 §12.4): each hue is moved by multiples of 360 relative to the
// previous one.
func fixHues(hues []float64, method string) {
	for i := range hues {
		hues[i] = pyMod(hues[i], 360)
	}
	for i := 1; i < len(hues); i++ {
		d := hues[i] - hues[i-1]
		switch method {
		case "shorter":
			if d > 180 {
				hues[i] -= 360
			} else if d < -180 {
				hues[i] += 360
			}
		case "longer":
			if 0 < d && d < 180 {
				hues[i] -= 360
			} else if -180 < d && d <= 0 {
				hues[i] += 360
			}
		case "increasing":
			if d < 0 {
				hues[i] += 360
			}
		case "decreasing":
			if d > 0 {
				hues[i] -= 360
			}
		}
	}
}

// Matrices between linear sRGB and XYZ with a D65 white, and between the
// Bradford-adapted whites (CSS Color 4 §17).
var (
	linearSRGBToXYZ = [3][3]float64{
		{506752.0 / 1228815, 87881.0 / 245763, 12673.0 / 70218},
		{87098.0 / 409605, 175762.0 / 245763, 12673.0 / 175545},
		{7918.0 / 409605, 87881.0 / 737289, 1001167.0 / 1053270},
	}
	linearP3ToXYZ = [3][3]float64{
		{608311.0 / 1250200, 189793.0 / 714400, 198249.0 / 1000160},
		{35783.0 / 156275, 247089.0 / 357200, 198249.0 / 2500400},
		{0, 32229.0 / 714400, 5220913.0 / 5000800},
	}
	xyzD50ToD65 = [3][3]float64{
		{0.9554734527042182, -0.023098536874261423, 0.0632593086610217},
		{-0.028369706963208136, 1.0099954580058226, 0.021041398966943008},
		{0.012314001688319899, -0.020507696433477912, 1.3303659366080753},
	}
	xyzToLinearSRGB = invert3(linearSRGBToXYZ)
	xyzToLMS        = invert3(lmsToXYZ)
	lmsToOklab      = invert3(oklabToLMS)
)

func mul3(m [3][3]float64, v [3]float64) [3]float64 {
	var out [3]float64
	for i := range out {
		out[i] = m[i][0]*v[0] + m[i][1]*v[1] + m[i][2]*v[2]
	}
	return out
}

func invert3(m [3][3]float64) [3][3]float64 {
	a, b, c := m[0][0], m[0][1], m[0][2]
	d, e, f := m[1][0], m[1][1], m[1][2]
	g, h, i := m[2][0], m[2][1], m[2][2]
	det := a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
	return [3][3]float64{
		{(e*i - f*h) / det, (c*h - b*i) / det, (b*f - c*e) / det},
		{(f*g - d*i) / det, (a*i - c*g) / det, (c*d - a*f) / det},
		{(d*h - e*g) / det, (b*g - a*h) / det, (a*e - b*d) / det},
	}
}

func srgbToLinear(v float64) float64 {
	if a := math.Abs(v); a <= 0.04045 {
		return v / 12.92
	} else {
		return math.Copysign(math.Pow((a+0.055)/1.055, 2.4), v)
	}
}

func linearToSRGB(v float64) float64 {
	if a := math.Abs(v); a <= 0.0031308 {
		return v * 12.92
	} else {
		return math.Copysign(1.055*math.Pow(a, 1/2.4)-0.055, v)
	}
}

// convertForMix converts c to the coordinates of an interpolation space.
// Undefined coordinates stay NaN when c already is in that space; the hue of
// a color without chroma is undefined (CSS Color 4 §4.4). It is false for
// color spaces that are not supported.
func convertForMix(c Color, space string) ([3]float64, bool) {
	if len(c.Coordinates) != 3 {
		return [3]float64{}, false
	}
	if c.Space == space {
		return [3]float64{c.Coordinates[0], c.Coordinates[1], c.Coordinates[2]}, true
	}
	if space == Oklch && c.Space == Oklab {
		return oklabToOklch(c.Coordinates[0], c.Coordinates[1], c.Coordinates[2]), true
	}
	xyz, ok := toXYZD65(c)
	if !ok {
		return [3]float64{}, false
	}
	switch space {
	case SRGB:
		rgb := mul3(xyzToLinearSRGB, xyz)
		return [3]float64{linearToSRGB(rgb[0]), linearToSRGB(rgb[1]), linearToSRGB(rgb[2])}, true
	case SRGBLinear:
		return mul3(xyzToLinearSRGB, xyz), true
	}
	lab := xyzToOklab(xyz)
	if space == Oklch {
		return oklabToOklch(lab[0], lab[1], lab[2]), true
	}
	return lab, true
}

// oklabToOklch converts rectangular to polar coordinates. A color without
// chroma has no hue.
func oklabToOklch(l, a, b float64) [3]float64 {
	chroma := math.Hypot(a, b)
	hue := math.NaN()
	if chroma > 4e-6 {
		hue = pyMod(degrees(math.Atan2(b, a)), 360)
	}
	return [3]float64{l, chroma, hue}
}

func xyzToOklab(xyz [3]float64) [3]float64 {
	lms := mul3(xyzToLMS, xyz)
	for i := range lms {
		lms[i] = math.Cbrt(lms[i])
	}
	return mul3(lmsToOklab, lms)
}

// toXYZD65 converts the colors that can be mixed to XYZ with a D65 white.
func toXYZD65(c Color) ([3]float64, bool) {
	v := [3]float64{}
	for i := range v {
		if x := c.Coordinates[i]; !math.IsNaN(x) {
			v[i] = x
		}
	}
	switch c.Space {
	case SRGB, HSL, HWB:
		rgb, ok := c.To(SRGB)
		if !ok {
			return v, false
		}
		var lin [3]float64
		for i := range lin {
			lin[i] = srgbToLinear(rgb.Coordinates[i])
		}
		return mul3(linearSRGBToXYZ, lin), true
	case SRGBLinear:
		return mul3(linearSRGBToXYZ, v), true
	case DisplayP3:
		var lin [3]float64
		for i := range lin {
			lin[i] = srgbToLinear(v[i])
		}
		return mul3(linearP3ToXYZ, lin), true
	case XYZD65:
		return v, true
	case XYZD50:
		return mul3(xyzD50ToD65, v), true
	case Lab, LCH:
		xyz, ok := c.To(XYZD50)
		if !ok {
			return v, false
		}
		return mul3(xyzD50ToD65, [3]float64{xyz.Coordinates[0], xyz.Coordinates[1], xyz.Coordinates[2]}), true
	case Oklab, Oklch:
		xyz, ok := c.To(XYZD65)
		if !ok {
			return v, false
		}
		return [3]float64{xyz.Coordinates[0], xyz.Coordinates[1], xyz.Coordinates[2]}, true
	}
	return v, false
}

// mixedToSRGB converts coordinates in an interpolation space to sRGB, which
// may be out of the gamut.
func mixedToSRGB(v [3]float64, space string) ([3]float64, bool) {
	switch space {
	case SRGB:
		return v, true
	case SRGBLinear:
		return [3]float64{linearToSRGB(v[0]), linearToSRGB(v[1]), linearToSRGB(v[2])}, true
	}
	c := NewColor(space, v[:], 1)
	xyz, ok := c.To(XYZD65)
	if !ok {
		return v, false
	}
	rgb := mul3(xyzToLinearSRGB, [3]float64{xyz.Coordinates[0], xyz.Coordinates[1], xyz.Coordinates[2]})
	return [3]float64{linearToSRGB(rgb[0]), linearToSRGB(rgb[1]), linearToSRGB(rgb[2])}, true
}
