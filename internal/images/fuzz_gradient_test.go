package images

import (
	"encoding/binary"
	"math"
	"regexp"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// fuzzLength reads a length from a flag byte and a value: no length when
// bit 0 is clear, a percentage when bit 1 is set, pixels otherwise.
func fuzzLength(flags byte, v float64) *props.Length {
	if flags&1 == 0 {
		return nil
	}
	l := props.Px(v)
	if flags&2 != 0 {
		l.Dimension.Unit = "%"
	}
	return &l
}

// fuzzGradientImage builds a gradient from fuzzed bytes. Each color stop
// takes 17 bytes: flags (position, hint, units, alpha) and two float64,
// the position and the hint after the stop. Values are anything CSS can
// compute, infinities included ("1e400px"), but not NaN.
func fuzzGradientImage(kind byte, a, b float64, data []byte) (Image, bool) {
	var g props.Gradient
	g.Repeating = kind&2 != 0
	alphas := [4]float64{1, 0.5, 0, 1e-9}
	for len(data) >= 17 && len(g.ColorStops) < 256 {
		flags := data[0]
		position := math.Float64frombits(binary.LittleEndian.Uint64(data[1:]))
		hint := math.Float64frombits(binary.LittleEndian.Uint64(data[9:]))
		data = data[17:]
		if math.IsNaN(position) || math.IsNaN(hint) {
			return nil, false
		}
		c := syntax.NewColor(syntax.SRGB, []float64{float64(flags>>6) / 3, 0.5, 1}, alphas[flags>>4&3])
		g.ColorStops = append(g.ColorStops, props.ColorStop{Color: props.Color{Color: c}, Position: fuzzLength(flags, position)})
		if h := fuzzLength(flags>>2, hint); h != nil {
			g.ColorHints = append(g.ColorHints, *h)
		} else {
			g.ColorHints = append(g.ColorHints, props.LengthKeyword("auto"))
		}
	}
	if len(g.ColorStops) == 0 {
		return nil, false
	}
	g.ColorHints = g.ColorHints[:len(g.ColorStops)-1]
	if math.IsNaN(a) || math.IsNaN(b) {
		return nil, false
	}
	if kind&1 == 0 {
		l := &props.LinearGradient{Gradient: g, DirectionType: "angle", Angle: a}
		if kind&4 != 0 {
			corners := []props.Keyword{"top_left", "top_right", "bottom_left", "bottom_right"}
			l.DirectionType, l.Corner = "corner", corners[kind>>3&3]
		}
		return NewLinearGradient(l, syntax.Color{}), true
	}
	r := &props.RadialGradient{Gradient: g, Shape: "ellipse", SizeType: "keyword"}
	if kind&4 != 0 {
		r.Shape = "circle"
	}
	sizes := []props.Keyword{"closest-side", "farthest-side", "closest-corner", "farthest-corner"}
	r.SizeKeyword = sizes[kind>>3&3]
	if kind&0x20 != 0 {
		r.SizeType = "explicit"
		r.SizeExplicit = [2]props.Length{*fuzzLength(1|kind>>5&2, a), *fuzzLength(1|kind>>6&2, b)}
	}
	r.Center = props.Position{OriginX: "left", X: props.Px(a), OriginY: "top", Y: props.Px(b)}
	if kind&0x80 != 0 {
		r.Center = props.Position{OriginX: "right", X: *fuzzLength(3, a), OriginY: "bottom", Y: props.Px(-b)}
	}
	return NewRadialGradient(r, syntax.Color{}), true
}

var nonFinite = regexp.MustCompile(`(^|[\s\[\]])-?(nan|inf)([\s\[\]]|$)`)

// FuzzGradient lays out and paints gradients with any stops, hints, angles,
// centers and sizes, in boxes of any size, and checks that the shadings
// have finite coordinates, finite and bounded exponents, and a bounded
// number of stops.
func FuzzGradient(f *testing.F) {
	stop := func(flags byte, position, hint float64) []byte {
		out := []byte{flags}
		out = binary.LittleEndian.AppendUint64(out, math.Float64bits(position))
		return binary.LittleEndian.AppendUint64(out, math.Float64bits(hint))
	}
	join := func(stops ...[]byte) []byte {
		var out []byte
		for _, s := range stops {
			out = append(out, s...)
		}
		return out
	}
	twoStops := join(stop(1, 0, 0), stop(1, 100, 0))
	hinted := join(stop(1|4, 0, math.Nextafter(100, 0)), stop(1, 100, 0))
	f.Add(byte(0), 400.0, 300.0, 0.5, 0.0, twoStops)
	f.Add(byte(2), 400.0, 300.0, 1.0, 0.0, join(stop(1, 0, 0), stop(1, 0.00001, 0)))
	f.Add(byte(4|8), 1.0, 1e6, 0.0, 0.0, hinted)
	f.Add(byte(1), 400.0, 300.0, 200.0, 150.0, join(stop(0x30, 0, 0), stop(0, 0, 0), stop(1|0x10, 50, 0)))
	f.Add(byte(3|4), 400.0, 300.0, 200.0, 150.0, join(stop(1, 300, 0), stop(1, 300.00001, 0)))
	f.Add(byte(3|0x20), 400.0, 300.0, 0.0, 10.0, join(stop(1, -50, 0), stop(1|4|8, 20, 50), stop(1|2, 100, 0)))
	f.Add(byte(1|0x80), 0.0, 300.0, math.Inf(1), 1.0, join(stop(1, math.Inf(-1), 0), stop(1, math.Inf(1), 0)))
	f.Add(byte(0), 400.0, 300.0, math.Pi, 0.0, join(stop(1, -math.MaxFloat64, 0), stop(1|4, math.MaxFloat64, math.MaxFloat64/2)))
	f.Fuzz(func(t *testing.T, kind byte, width, height, a, b float64, data []byte) {
		if !(width >= 0 && width <= 1e7 && height >= 0 && height <= 1e7) {
			t.Skip()
		}
		img, ok := fuzzGradientImage(kind, a, b, data)
		if !ok {
			t.Skip()
		}
		var l gradientLayout
		switch g := img.(type) {
		case *LinearGradient:
			l = g.layout(nil, width, height)
		case *RadialGradient:
			l = g.layout(nil, width, height)
		}
		if l.kind == gradientLinear || l.kind == gradientRadial {
			stops := len(fuzzStops(data))
			if n := len(l.colors); n < 2 || n > maxRepeatedStops+2*stops+4 || len(l.positions) != n || len(l.hints) < n-1 {
				t.Fatalf("%d colors, %d positions, %d hints from %d stops", n, len(l.positions), len(l.hints), stops)
			}
			for i, p := range l.positions {
				if math.IsNaN(p) || math.IsInf(p, 0) || i > 0 && p < l.positions[i-1] {
					t.Fatalf("positions %v", l.positions)
				}
			}
			for _, p := range l.points {
				if math.IsNaN(p) || math.IsInf(p, 0) {
					t.Fatalf("points %v", l.points)
				}
			}
			for _, h := range l.hints {
				if !(h >= 0 && h <= maxHint) {
					t.Fatalf("hints %v", l.hints)
				}
			}
			if !(l.scaleY > 0) || math.IsInf(l.scaleY, 0) {
				t.Fatalf("scaleY %g", l.scaleY)
			}
		}
		pdf := renderPDF(t, 400, 300, func(s *stream.Stream) { img.Draw(s, width, height, "auto") })
		if m := nonFinite.Find(pdf); m != nil {
			t.Fatalf("non-finite number %q in the PDF", m)
		}
	})
}

// fuzzStops returns the 17-byte stops of a fuzzed gradient.
func fuzzStops(data []byte) [][]byte {
	var out [][]byte
	for len(data) >= 17 && len(out) < 256 {
		out = append(out, data[:17])
		data = data[17:]
	}
	return out
}
