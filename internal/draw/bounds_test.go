package draw_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// nonFinite matches the spellings of NaN and infinities in a PDF. PDF numbers
// have no such values (ISO 32000-2 §7.3.3).
var nonFinite = regexp.MustCompile(`(?i)\b(nan|[+-]?inf)\b`)

// hugeNumber matches a number with 40 digits or more, beyond the range of a
// PDF real (about 3.4e38, ISO 32000-2 Annex C).
var hugeNumber = regexp.MustCompile(`\d{40,}`)

// renderBounded renders html and fails the test when the PDF is larger than
// limit bytes or holds a number that no reader accepts.
func renderBounded(t *testing.T, html string, limit int) string {
	t.Helper()
	pdf := string(rendertest.PDF(t, "<style>@page{size:200px}body{margin:0}</style>"+html))
	if len(pdf) > limit {
		t.Fatalf("PDF is %d bytes, want at most %d", len(pdf), limit)
	}
	if loc := nonFinite.FindStringIndex(pdf); loc != nil {
		t.Fatalf("PDF has a non-finite number: ...%q...", pdf[max(0, loc[0]-60):min(len(pdf), loc[1]+20)])
	}
	if loc := hugeNumber.FindStringIndex(pdf); loc != nil {
		t.Fatalf("PDF has a number out of the range of a PDF real: ...%q...", pdf[max(0, loc[0]-30):min(len(pdf), loc[1]+10)])
	}
	return pdf
}

// A dotted or dashed side with a sub-pixel width has more dots than any
// output can show. The painting operators of a side are bounded: past the
// bound the side is drawn solid.
func TestThinDashedAndDottedBordersAreBounded(t *testing.T) {
	tests := []struct{ name, html string }{
		{"dashed sides", `<div style="width:20000px;height:10px;border-style:dashed dotted;border-width:0.02px 1px;border-color:red blue"></div>`},
		{"dotted rounded", `<div style="width:4000px;height:10px;border:0.02px dotted red;border-radius:3px"></div>`},
		{"dashed rounded", `<div style="width:30000px;height:3000px;border:0.01px dashed red;border-radius:50px"></div>`},
		{"outline", `<div style="width:20000px;height:10px;outline:0.02px dashed red"></div>`},
		{"outline far away", `<div style="width:50px;height:50px;outline:5px dotted red;outline-offset:100000px"></div>`},
		{"column rule", `<div style="column-count:3;column-rule:0.01px dashed red;column-gap:0;height:30000px">` + strings.Repeat("word ", 50) + `</div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renderBounded(t, tt.html, 1<<20)
		})
	}
}

// Dashes within the bound are still dashes.
func TestDashedBorderWithinTheBoundKeepsItsDashes(t *testing.T) {
	pdf := renderBounded(t, `<div style="width:100px;height:20px;border-style:dashed dotted;border-width:2px;border-color:red blue"></div>`, 1<<20)
	if n := strings.Count(pdf, " re\n"); n < 20 {
		t.Errorf("%d rectangles, want one per dash", n)
	}
}

// A uniform border of dots or dashes is one stroke with a dash array. One with
// too many dashes for a viewer is drawn solid.
func TestUniformThinDashedBorderIsDrawnSolid(t *testing.T) {
	for _, style := range []string{"dotted", "dashed"} {
		t.Run(style, func(t *testing.T) {
			// The short sides keep their dashes.
			pdf := renderBounded(t, `<div style="width:20000px;height:10px;border:0.02px `+style+` red"></div>`, 1<<18)
			if strings.Contains(pdf, " d\n") {
				t.Errorf("the border has a dash array, want a solid border")
			}
		})
	}
	t.Run("within the bound", func(t *testing.T) {
		pdf := renderBounded(t, `<div style="width:100px;height:10px;border:1px dashed red"></div>`, 1<<16)
		if !strings.Contains(pdf, " d\n") {
			t.Errorf("the border has no dash array")
		}
	})
}
