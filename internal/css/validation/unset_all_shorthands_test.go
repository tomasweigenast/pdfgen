package validation

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// A global keyword applies to every shorthand, so unset must expand to unset
// on each of its longhands.
func TestEveryShorthandAcceptsUnset(t *testing.T) {
	for name := range expanders {
		got := expandToMap(t, name+": unset")
		if len(got) == 0 {
			t.Errorf("%s: unset expands to no longhand", name)
			continue
		}
		for longhand, v := range got {
			if v != props.Keyword("unset") {
				t.Errorf("%s: unset sets %s to %#v", name, longhand, v)
			}
		}
	}
}
