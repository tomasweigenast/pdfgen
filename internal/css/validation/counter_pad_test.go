package validation

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

func TestCounterPadBounded(t *testing.T) {
	for css, want := range map[string]int{
		`pad: 2000000000 "0"`:           maxCounterPad,
		`pad: "0" 99999999999999999999`: maxCounterPad,
		`pad: 3 "0"`:                    3,
		// The padding, not only the width, is bounded.
		`pad: 1000 "` + strings.Repeat("x", 20000) + `"`: 0,
		`pad: 1000 "abcd"`: maxCounterPad / 4,
	} {
		got := PreprocessDescriptors(nil, "counter-style", "", syntax.ParseBlocksContents(css, false, false))
		if len(got) != 1 || got[0].Value.(CounterPad).Width != want {
			t.Errorf("%q = %#v, want width %d", css, got, want)
		}
	}
	// Additive weights are not pad widths and keep their value.
	got := PreprocessDescriptors(nil, "counter-style", "", syntax.ParseBlocksContents(`additive-symbols: 2000000000 x`, false, false))
	if len(got) != 1 || got[0].Value.([]CounterPad)[0].Width != 2000000000 {
		t.Errorf("additive-symbols = %#v", got)
	}
}
