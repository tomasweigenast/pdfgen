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
		{"dotted corners longer than the side", `<div style="width:100px;height:3000000px;border:5px dotted red;border-radius:10px 50%"></div>`},
		{"dashed corners longer than the side", `<div style="width:100px;height:3000000px;border:5px dashed red;border-radius:10px 50%"></div>`},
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

// Dots and dashes closer than a device pixel print the same as a solid side,
// but each of them is a path of its own: twenty empty boxes with a border of
// 0.02px dots made 50 MB of page content. Such sides are drawn solid, in each
// of the ways that a side is cut into dots or dashes. Thin sides of the other
// styles are a few rings and stay bounded.
func TestSubPixelDotsAndDashesAreDrawnSolid(t *testing.T) {
	tests := []struct{ name, style, element string }{
		{"dotted rounded", "div{border:0.02px dotted red;border-radius:3px}", "<div></div>"},
		{"dashed rounded", "div{border:0.01px dashed red;border-radius:3px}", "<div></div>"},
		{"dotted elliptical corners", "div{border:0.02px dotted red;border-radius:100px / 3px;height:50px}", "<div></div>"},
		{"dotted sides of mixed widths", "div{border-style:dotted;border-width:0.02px 1px;height:1px}", "<div></div>"},
		{"dotted sides of mixed colors", "div{border:0.02px dotted red;border-left-color:blue}", "<div></div>"},
		{"uniform dotted", "div{border:0.02px dotted red}", "<div></div>"},
		{"dotted outline", "div{outline:0.02px dotted red}", "<div></div>"},
		{"dashed outline", "div{outline:0.01px dashed red}", "<div></div>"},
		{"dotted column rule", "div{column-count:2;column-rule:0.02px dotted red;column-gap:0;height:150px}", "<div>a<br>b<br>c</div>"},
		{"dotted decoration", "p{margin:0;text-decoration:underline dotted;text-decoration-thickness:0.01px}", "<p>aaaa</p>"},
		{"double rounded", "div{border:0.02px double red;border-radius:3px}", "<div></div>"},
		{"ridge rounded", "div{border:0.02px ridge red;border-radius:3px}", "<div></div>"},
		{"groove sides of mixed colors", "div{border:0.02px groove red;border-left-color:blue}", "<div></div>"},
	}
	const elements = 20
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdf := renderBounded(t, "<style>"+tt.style+"</style>"+strings.Repeat(tt.element, elements), 1<<16)
			// A solid side of a rounded box is two rounded rectangles of four
			// curves, four for ridge and groove. A dotted one has four curves
			// per dot.
			if n := strings.Count(pdf, " c\n"); n > elements*4*16 {
				t.Errorf("the borders have %d curves, want solid sides", n)
			}
			// A solid side of a square box is up to four rectangles, for
			// ridge and groove, and a page has a few more.
			if n := strings.Count(pdf, " re\n"); n > elements*4*5 {
				t.Errorf("the borders have %d rectangles, want solid sides", n)
			}
			if strings.Contains(pdf, " d\n") {
				t.Errorf("the borders have a dash array, want solid sides")
			}
		})
	}
}

// Dots and dashes that a transform makes larger than a device pixel keep their
// shape, also inside a group of an element with an opacity.
func TestScaledSubPixelDotsKeepTheirShape(t *testing.T) {
	const dotted = "width:1px;height:1px;border:0.02px dotted red;border-radius:0.1px"
	const wavy = "margin:0;font-size:2px;text-decoration:underline wavy;text-decoration-thickness:0.02px"
	tests := []struct{ name, html string }{
		{"border", `<div style="transform:scale(100);transform-origin:0 0;` + dotted + `"></div>`},
		{"border in a group", `<div style="transform:scale(100);transform-origin:0 0"><div style="opacity:.5;` + dotted + `"></div></div>`},
		{"wave", `<p style="transform:scale(100);transform-origin:0 0;` + wavy + `">aa</p>`},
		{"wave in a group", `<div style="transform:scale(100);transform-origin:0 0"><p style="opacity:.5;` + wavy + `">aa</p></div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdf := renderBounded(t, tt.html, 1<<20)
			if n := strings.Count(pdf, " c\n"); n < 40 {
				t.Errorf("%d curves, want the dots or the wave", n)
			}
		})
	}
}

// Dots of half a pixel keep their shape: the bound only meets patterns finer
// than any output. The tests render at a zoom where a pixel is 0.1pt, so the
// period of these dots is 0.1pt and the bound is 0.06pt.
func TestThinVisibleDotsKeepTheirShape(t *testing.T) {
	pdf := renderBounded(t, `<div style="width:100px;height:20px;border:0.5px dotted red;border-radius:3px"></div>`, 1<<20)
	if n := strings.Count(pdf, " c\n"); n < 800 {
		t.Errorf("%d curves, want four per dot", n)
	}
}

// A wave decoration narrower than a device pixel prints as a straight line as
// thick as the wave, instead of thousands of curves for each line of text.
func TestSubPixelWaveIsDrawnStraight(t *testing.T) {
	pdf := renderBounded(t, "<style>p{margin:0;text-decoration:underline wavy;text-decoration-thickness:0.0005px}</style>"+
		strings.Repeat("<p>"+strings.Repeat("a", 40)+"</p>", 20), 1<<16)
	if n := strings.Count(pdf, " c\n"); n > 0 {
		t.Errorf("the decorations have %d curves, want straight lines", n)
	}
}
