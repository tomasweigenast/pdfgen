package counters

import (
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/validation"
)

func renderNoPanic(t *testing.T, r Registry, value int, style props.ListStyleType) (out string) {
	t.Helper()
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("RenderValue(%d) panicked: %v", value, p)
		}
	}()
	return r.RenderValue(value, style)
}

func TestNumericMinInt(t *testing.T) {
	r := smallRegistry()
	r["three"] = &Style{System: &validation.CounterSystem{Kind: "numeric"}, Symbols: symbols("a", "b", "c")}
	got := renderNoPanic(t, r, math.MinInt, Named("three"))
	if len(got) > maxRepresentationLen {
		t.Fatalf("length %d over the cap", len(got))
	}
}

func TestSymbolicRepeatIsBounded(t *testing.T) {
	r := smallRegistry()
	r["star"] = &Style{System: &validation.CounterSystem{Kind: "symbolic"}, Symbols: symbols("ab")}
	for _, v := range []int{1 << 20, 1 << 26, math.MaxInt} {
		got := renderNoPanic(t, r, v, Named("star"))
		if len(got) > maxRepresentationLen {
			t.Errorf("value %d: length %d over the cap", v, len(got))
		}
	}
}

func TestAdditiveRepeatIsBounded(t *testing.T) {
	r := smallRegistry()
	r["tally"] = &Style{
		System:          &validation.CounterSystem{Kind: "additive"},
		AdditiveSymbols: []validation.CounterPad{{Width: 1, Symbol: stringSymbol("|")}},
	}
	for _, v := range []int{1 << 20, 1 << 26, math.MaxInt} {
		got := renderNoPanic(t, r, v, Named("tally"))
		if len(got) > maxRepresentationLen {
			t.Errorf("value %d: length %d over the cap", v, len(got))
		}
	}
}

func TestPadIsBounded(t *testing.T) {
	r := smallRegistry()
	r["wide"] = &Style{
		System: &validation.CounterSystem{Kind: "extends", Extends: "decimal"},
		Pad:    &validation.CounterPad{Width: 1 << 26, Symbol: stringSymbol("0")},
	}
	got := renderNoPanic(t, r, 7, Named("wide"))
	if len(got) > maxRepresentationLen {
		t.Errorf("length %d over the cap", len(got))
	}
}
