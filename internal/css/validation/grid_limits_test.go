package validation

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// expandedTracks counts the tracks and line-name items a template expands to
// once its repeat() are unrolled, as layout does.
func expandedTracks(items []props.GridItem) int {
	n := 0
	for _, item := range items {
		if item.Kind == props.GridRepeat {
			count := item.Count
			if count == 0 {
				count = 1
			}
			n += count * max(1, expandedTracks(item.Items))
			continue
		}
		n++
	}
	return n
}

func TestGridRepeatClamped(t *testing.T) {
	for _, css := range []string{
		"grid-template-columns: repeat(100000000, 1px)",
		"grid-template-columns: repeat(9223372036854775807, 1px 2px [a] 3px)",
		"grid-template-rows: repeat(5000, 1px) repeat(5000, 1px) repeat(5000, 1px)",
		"grid-template-columns: subgrid repeat(100000000000, [a])",
		"grid-template-columns: subgrid repeat(100000000000, [a] [b])",
	} {
		v, ok := getValue(t, css, "").(props.GridTemplate)
		if !ok {
			t.Fatalf("%q: not a grid template", css)
		}
		// Each item past the limit adds at most one repeat of its tracks.
		if n := expandedTracks(v.Items); n > 2*maxGridLines {
			t.Errorf("%q: expands to %d items, want at most %d", css, n, 2*maxGridLines)
		}
	}
	v := getValue(t, "grid-template-columns: repeat(3, 1px)", "").(props.GridTemplate)
	if v.Items[1].Count != 3 {
		t.Errorf("small repeat count changed to %d", v.Items[1].Count)
	}
}

func TestGridLineClamped(t *testing.T) {
	for css, want := range map[string]props.GridLine{
		"grid-row-start: 100000000":         {N: maxGridLines},
		"grid-row-start: -100000000":        {N: -maxGridLines},
		"grid-column-end: 99999999999 a":    {N: maxGridLines, Ident: "a"},
		"grid-column-end: span 100000000":   {Span: true, N: maxGridLines},
		"grid-column-end: span 100000000 b": {Span: true, N: maxGridLines, Ident: "b"},
		"grid-row-end: 7":                   {N: 7},
		"grid-row-end: span 3":              {Span: true, N: 3},
	} {
		if got := getValue(t, css, ""); got != want {
			t.Errorf("%q = %#v, want %#v", css, got, want)
		}
	}
}

func TestValidateEmptyValue(t *testing.T) {
	for id := range props.NumProps() {
		name := props.Table[id].Name
		if v, err := Validate(nil, name, ""); v != nil || err == nil {
			t.Errorf("%s: empty value accepted as %#v", name, v)
		}
	}
}

func TestGridSpanBelowLayoutBudget(t *testing.T) {
	// Spans on both axes make layout cost grow with their product.
	if v := getValue(t, "grid-row-end: span 10000", "").(props.GridLine); v.N > 1000 {
		t.Errorf("span kept at %d, want at most 1000", v.N)
	}
}
