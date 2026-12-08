package validation

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestTabSizeSpacesBounded(t *testing.T) {
	for css, want := range map[string]props.Value{
		// Layout repeats a space this many times: a negative count panics.
		"tab-size: -1":                   props.LengthNumber(0),
		"tab-size: -9223372036854775808": props.LengthNumber(0),
		"tab-size: 100000000":            props.LengthNumber(maxTabSizeSpaces),
		"tab-size: 4":                    props.LengthNumber(4),
	} {
		if got := getValue(t, css, ""); got != want {
			t.Errorf("%q = %#v, want %#v", css, got, want)
		}
	}
}
