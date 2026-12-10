package counters

import (
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/validation"
)

// reader hands out bytes of the fuzz input, zeros once it is exhausted.
type reader struct {
	data []byte
	pos  int
}

func (r *reader) byte() byte {
	if r.pos >= len(r.data) {
		return 0
	}
	b := r.data[r.pos]
	r.pos++
	return b
}

func (r *reader) pick(n int) int { return int(r.byte()) % n }

func (r *reader) int64() int64 {
	var v uint64
	for i := 0; i < 8; i++ {
		v = v<<8 | uint64(r.byte())
	}
	return int64(v)
}

var fuzzSystems = []string{"cyclic", "fixed", "symbolic", "alphabetic", "numeric", "additive", "extends"}
var fuzzNames = []string{"a", "b", "c", "decimal", "disc"}
var fuzzGlyphs = []string{"", "x", "ab", "é", "日本", "\U0001F600"}

func (r *reader) symbols(max int) []validation.CounterSymbol {
	n := r.pick(max + 1)
	out := make([]validation.CounterSymbol, n)
	for i := range out {
		out[i] = stringSymbol(fuzzGlyphs[r.pick(len(fuzzGlyphs))])
	}
	return out
}

// style builds a counter style whose fallback and extends point into
// fuzzNames, so that chains and cycles come up.
func (r *reader) style() *Style {
	s := &Style{}
	kind := fuzzSystems[r.pick(len(fuzzSystems))]
	switch kind {
	case "extends":
		s.System = &validation.CounterSystem{Kind: kind, Extends: fuzzNames[r.pick(len(fuzzNames))]}
	case "fixed":
		s.System = &validation.CounterSystem{Kind: kind, Number: int(r.int64() % 1000)}
	default:
		s.System = &validation.CounterSystem{Kind: kind}
	}
	if r.byte()&1 == 1 {
		s.Symbols = r.symbols(6)
	}
	if r.byte()&1 == 1 {
		for i, n := 0, r.pick(5); i < n; i++ {
			s.AdditiveSymbols = append(s.AdditiveSymbols, validation.CounterPad{
				Width:  int(r.int64() % 5000),
				Symbol: stringSymbol(fuzzGlyphs[r.pick(len(fuzzGlyphs))]),
			})
		}
	}
	if r.byte()&1 == 1 {
		s.Pad = &validation.CounterPad{Width: int(r.int64()), Symbol: stringSymbol(fuzzGlyphs[r.pick(len(fuzzGlyphs))])}
	}
	if r.byte()&1 == 1 {
		s.Negative = r.symbols(2)
		for len(s.Negative) < 2 {
			s.Negative = append(s.Negative, stringSymbol(""))
		}
	}
	if r.byte()&1 == 1 {
		s.Fallback = fuzzNames[r.pick(len(fuzzNames))]
	}
	switch r.pick(4) {
	case 0:
		s.Range = []validation.CounterRange{{Auto: true}}
	case 1:
		s.Range = []validation.CounterRange{{Lower: math.Inf(-1), Upper: math.Inf(1)}}
	case 2:
		s.Range = []validation.CounterRange{{Lower: float64(r.int64()), Upper: float64(r.int64())}}
	}
	return s
}

// FuzzRenderValue checks that no counter style and value, whatever the
// extends and fallback chains, panics or produces an unbounded representation.
func FuzzRenderValue(f *testing.F) {
	f.Add([]byte{2, 1, 2, 5}, int64(1<<40))
	f.Add([]byte{5, 0, 1, 1, 1, 1}, int64(math.MaxInt64))
	f.Add([]byte{4, 1, 3, 1, 1, 1}, int64(math.MinInt64))
	f.Add([]byte{6, 0, 0, 0, 0, 1, 3}, int64(-3))
	f.Add([]byte{0, 1, 1, 0, 0, 0, 1, 0}, int64(7))
	f.Fuzz(func(t *testing.T, data []byte, value int64) {
		r := &reader{data: data}
		reg := smallRegistry()
		for _, name := range fuzzNames[:3] {
			reg[name] = r.style()
		}
		anon := props.ListStyleType{Kind: props.ListStyleSymbols, Name: fuzzSystems[r.pick(6)]}
		for _, g := range r.symbols(4) {
			anon.Symbols = append(anon.Symbols, g.Value)
		}
		// Extending styles inherit padding and ranges, so the bound is the
		// representation plus its fixed affixes, not the representation alone.
		limit := maxRepresentationLen + 4*maxRepresentationLen
		for _, style := range []props.ListStyleType{Named("a"), Named("b"), Named("c"), Named("decimal"), anon} {
			for _, v := range []int{int(value), -int(value), int(value) / 3} {
				if got := reg.RenderValue(v, style); len(got) > limit {
					t.Fatalf("style %+v value %d: %d bytes", style, v, len(got))
				}
				if got := reg.RenderMarker(style, v); len(got) > limit {
					t.Fatalf("marker %+v value %d: %d bytes", style, v, len(got))
				}
			}
		}
	})
}
