package svg_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// renderSVG renders an SVG document as an image and returns the PDF and the
// messages logged while doing so.
func renderSVG(t *testing.T, svg string) ([]byte, []string) {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	data := base64.StdEncoding.EncodeToString([]byte(svg))
	pdf := rendertest.PDF(t, `<style>@page { size: 100px }</style><img width="100" height="100" src="data:image/svg+xml;base64,`+data+`">`)
	return pdf, logs.Lines()
}

func assertRenderFails(t *testing.T, svg string) {
	t.Helper()
	_, lines := renderSVG(t, svg)
	for _, line := range lines {
		if strings.Contains(line, "Failed to render SVG image") {
			return
		}
	}
	t.Errorf("rendering did not fail, logs: %q", lines)
}

func TestRecursiveReferencesFailTheImage(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	for name, svg := range map[string]string{
		"clip path in itself": head + `<clipPath id="c" clip-path="url(#c)"><rect width="50" height="50"/></clipPath>
			<rect width="100" height="100" clip-path="url(#c)"/></svg>`,
		"clip paths in each other": head + `<clipPath id="a" clip-path="url(#b)"><rect width="50" height="50"/></clipPath>
			<clipPath id="b" clip-path="url(#a)"><rect width="50" height="50"/></clipPath>
			<rect width="100" height="100" clip-path="url(#a)"/></svg>`,
		"clip path child using the clip path": head + `<clipPath id="a"><rect width="50" height="50" clip-path="url(#a)"/></clipPath>
			<rect width="100" height="100" clip-path="url(#a)"/></svg>`,
		"mask in itself": head + `<mask id="m" mask="url(#m)"><rect width="50" height="50" fill="white"/></mask>
			<rect width="100" height="100" mask="url(#m)"/></svg>`,
		"mask child using the mask": head + `<mask id="m"><rect width="50" height="50" fill="white" mask="url(#m)"/></mask>
			<rect width="100" height="100" mask="url(#m)"/></svg>`,
		"marker on its own content": head + `<marker id="m" markerWidth="10" markerHeight="10"><path d="M0 0L5 5" stroke="red" marker-end="url(#m)"/></marker>
			<path d="M10 10L50 50" stroke="blue" marker-start="url(#m)" marker-end="url(#m)"/></svg>`,
	} {
		t.Run(name, func(t *testing.T) { assertRenderFails(t, svg) })
	}
}

func TestUseOfAncestorsFailsTheImageWhenMeasured(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	for name, svg := range map[string]string{
		"symbol using itself": head + `<defs><symbol id="s"><g><use href="#s"/></g></symbol></defs><use href="#s"/></svg>`,
		"svg using itself":    head + `<svg id="n"><use href="#n"/></svg><use href="#n" opacity=".5"/></svg>`,
	} {
		t.Run(name, func(t *testing.T) { assertRenderFails(t, svg) })
	}
}

func TestNestingTooDeepFailsTheImage(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">` +
		strings.Repeat("<g>", 3000) + `<rect width="10" height="10"/>` + strings.Repeat("</g>", 3000) + `</svg>`
	assertRenderFails(t, svg)
}

func TestDeepNestingBelowTheLimitDraws(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">` +
		strings.Repeat("<g>", 960) + `<rect width="10" height="10"/>` + strings.Repeat("</g>", 960) + `</svg>`
	_, lines := renderSVG(t, svg)
	if len(lines) > 0 {
		t.Errorf("logged %q", lines)
	}
}

func TestNonFiniteAnglesFailTheImage(t *testing.T) {
	for _, transform := range []string{"rotate(1e400)", "skewX(1e400)", "skewY(1e400)"} {
		t.Run(transform, func(t *testing.T) {
			assertRenderFails(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
				<rect width="10" height="10" transform="`+transform+`"/></svg>`)
		})
	}
}

func TestInfiniteTextRotationFailsTheImage(t *testing.T) {
	assertRenderFails(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<text y="20" rotate="1e400">a</text></svg>`)
}

// The text of the children of an element is fixed before any of them is
// drawn: an invalid rotation in nested text stops the drawing before the
// siblings that precede the text.
func TestInvalidNestedTextRotationFailsBeforeSiblings(t *testing.T) {
	for _, element := range []string{"tspan", "a"} {
		t.Run(element, func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			testutil.AssertPixels(t, `
				____
				____
				____
				____
			`, `<style>@page { size: 4px } svg { display: block }</style>
				<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4">
				<rect width="4" height="4" fill="red"/>
				<text y="2">a<`+element+` rotate="7px">b</`+element+`></text></svg>`)
			if lines := logs.Lines(); len(lines) != 1 || !strings.Contains(lines[0], "Failed to render SVG image") {
				t.Errorf("logged %q", lines)
			}
		})
	}
}

// An image whose children fail to be prepared fails each time it is drawn,
// instead of drawing the children prepared before the failure.
func TestImageFailingInItsChildrenFailsEachTimeItIsDrawn(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	svg := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4">
		<rect width="4" height="4" fill="red"/><text y="2">a<tspan rotate="7px">b</tspan></text></svg>`))
	testutil.AssertPixels(t, `
		________
		________
		________
		________
	`, `<style>@page { size: 8px 4px } img { float: left }</style>
		<img src="data:image/svg+xml;base64,`+svg+`"><img src="data:image/svg+xml;base64,`+svg+`">`)
	if lines := logs.Lines(); len(lines) != 2 {
		t.Errorf("logged %q", lines)
	}
}

func TestRepeatedRadialGradientWithInfiniteRadiusFailsTheImage(t *testing.T) {
	assertRenderFails(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<radialGradient id="g" r="5" spreadMethod="reflect">
			<stop offset="1" stop-color="red"/><stop offset="1e400" stop-color="blue"/>
		</radialGradient>
		<rect width="100" height="100" fill="url(#g)"/></svg>`)
}

// Squares that overflow fail the image, while infinite values are kept.
func TestOverflowingSquaresFailTheImage(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	for name, content := range map[string]string{
		"arc end point":    `<path d="M0 0 A5 5 0 0 0 1e160 0" stroke="black"/>`,
		"arc radius":       `<path d="M0 0 A1e160 1 0 0 0 10 10" stroke="black"/>`,
		"arc bounding box": `<svg><path d="M0 0 A1e160 1e-160 0 0 0 1 1" stroke="black"/></svg>`,
		"gradient vector": `<linearGradient id="g" gradientUnits="userSpaceOnUse" x2="1e160" spreadMethod="repeat">
			<stop stop-color="green"/><stop offset="1" stop-color="blue"/></linearGradient>
			<rect width="50" height="50" fill="url(#g)"/>`,
	} {
		t.Run(name, func(t *testing.T) {
			assertRenderFails(t, head+content+`<rect x="60" width="30" height="30"/></svg>`)
		})
	}
}

func TestInfiniteArcEndPointDraws(t *testing.T) {
	_, lines := renderSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<path d="M0 0 A5 5 0 0 0 1e400 0" stroke="black"/></svg>`)
	if len(lines) > 0 {
		t.Errorf("logged %q", lines)
	}
}

// An arc whose end point is exactly twice the radius away has a center on
// the chord: the square root of its offset must not go below zero, whether or
// not the platform fuses multiplications and subtractions.
func TestArcWithRadiusEqualToHalfChordHasFiniteCurves(t *testing.T) {
	pdf, lines := renderSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<path d="M10 10 a30 -30 30 1 1 50 50" stroke="blue" fill="none"/></svg>`)
	if len(lines) > 0 {
		t.Errorf("logged %q", lines)
	}
	if bytes.Contains(bytes.ToLower(pdf), []byte("nan")) {
		t.Error("the content stream has NaN coordinates")
	}
}

func TestRepeatedLinearGradientWithTinyVectorFailsTheImage(t *testing.T) {
	assertRenderFails(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<linearGradient id="g" x2="0.0000001" gradientUnits="userSpaceOnUse" spreadMethod="repeat">
			<stop offset="0" stop-color="red"/><stop offset="1" stop-color="blue"/>
		</linearGradient>
		<rect width="100" height="100" fill="url(#g)"/></svg>`)
}

func TestRepeatedRadialGradientWithTinyRadiusFailsTheImage(t *testing.T) {
	for _, spread := range []string{"repeat", "reflect"} {
		t.Run(spread, func(t *testing.T) {
			assertRenderFails(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
				<radialGradient id="g" r="0.0000001" gradientUnits="userSpaceOnUse" spreadMethod="`+spread+`">
					<stop offset="0" stop-color="red"/><stop offset="1" stop-color="blue"/>
				</radialGradient>
				<rect width="100" height="100" fill="url(#g)"/></svg>`)
		})
	}
}

func TestRadialGradientRepeatedInsideTooManyTimesFailsTheImage(t *testing.T) {
	assertRenderFails(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		<radialGradient id="g" r="1" fr="0.9999999" gradientUnits="userSpaceOnUse" spreadMethod="repeat">
			<stop offset="0" stop-color="red"/><stop offset="1" stop-color="blue"/>
		</radialGradient>
		<rect width="100" height="100" fill="url(#g)"/></svg>`)
}

func TestExponentialUseExpansionFailsTheImage(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><defs><rect id="l0" width="1" height="1"/>`)
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&b, `<g id="l%d">`, i)
		for range 10 {
			fmt.Fprintf(&b, `<use href="#l%d"/>`, i-1)
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</defs><use href="#l12"/><use href="#l12" opacity="0.5"/></svg>`)
	assertRenderFails(t, b.String())
}

// Nested SVG images share the limit of drawn nodes of the image that draws
// them: images of images expand exponentially too.
func TestExponentialNestedImagesFailTheImage(t *testing.T) {
	dir := t.TempDir()
	const levels = 6
	for i := range levels {
		body := `<rect width="1" height="1"/>`
		if i < levels-1 {
			body = strings.Repeat(fmt.Sprintf(`<image href="n%d.svg" width="10" height="10"/>`, i+1), 10)
		}
		svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">` + body + `</svg>`
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("n%d.svg", i)), []byte(svg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	logs := testutil.CaptureLogs(t)
	rendertest.PDF(t, `<style>@page { size: 100px }</style><img src="`+urls.PathToURL(filepath.Join(dir, "n0.svg"))+`">`)
	for _, line := range logs.Lines() {
		if strings.Contains(line, "Failed to render SVG image") {
			return
		}
	}
	t.Errorf("rendering did not fail, logs: %q", logs.Lines())
}

// maskFanOut returns an SVG document whose masks each hold two shapes masked
// by the previous mask, depth deep: each use of the last one draws 2^depth
// groups.
func maskFanOut(depth int) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><defs><mask id="m0"><rect width="100" height="100" fill="white"/></mask>`)
	for i := 1; i < depth; i++ {
		fmt.Fprintf(&b, `<mask id="m%d"><rect width="100" height="100" fill="white" mask="url(#m%d)"/><rect width="99" height="100" fill="white" mask="url(#m%d)"/></mask>`, i, i-1, i-1)
	}
	fmt.Fprintf(&b, `</defs><rect width="100" height="100" mask="url(#m%d)"/></svg>`, depth-1)
	return b.String()
}

// A document that fails is drawn as nothing: the groups it drew before it
// failed are taken back. Masks that fan out drew groups until the limit of
// nodes of the image, and kept them: 3 kB of SVG made 15 MB of PDF.
func TestFailedImageLeavesNothingInThePage(t *testing.T) {
	pdf, lines := renderSVG(t, maskFanOut(20))
	failed := false
	for _, line := range lines {
		failed = failed || strings.Contains(line, "Failed to render SVG image")
	}
	if !failed {
		t.Fatalf("rendering did not fail, logs: %q", lines)
	}
	if len(pdf) > 50_000 {
		t.Errorf("%d bytes of PDF for a failed image", len(pdf))
	}
	empty, _ := renderSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"/>`)
	if d := len(pdf) - len(empty); d > 1000 {
		t.Errorf("the failed image adds %d bytes to the PDF", d)
	}
}
