package validation

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestWritingMode(t *testing.T) {
	for _, k := range []string{"horizontal-tb", "vertical-rl", "vertical-lr"} {
		assertValue(t, "writing-mode: "+k, props.Keyword(k))
	}
	// The sideways writing modes and the SVG 1.1 values are not supported.
	for _, css := range []string{"sideways-rl", "sideways-lr", "tb-rl", "lr", "vertical", "auto", "1px", "vertical-rl vertical-lr"} {
		assertInvalid(t, "writing-mode: "+css)
	}
}

func TestTextOrientation(t *testing.T) {
	for _, k := range []string{"mixed", "upright"} {
		assertValue(t, "text-orientation: "+k, props.Keyword(k))
	}
	for _, css := range []string{"sideways", "sideways-right", "auto", "mixed upright", "0"} {
		assertInvalid(t, "text-orientation: "+css)
	}
}
