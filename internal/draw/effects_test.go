package draw_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/draw"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

const effectsSource = `
	<style>
		@page { size: %s; margin: 1px }
		body { margin: 0 }
		%s
	</style>
	%s`

func effectsDocument(size, css, body string) string {
	return fmt.Sprintf(effectsSource, size, css, body)
}

// The opacity of a filter applies to the element once its content is
// composited: overlapping children do not show through each other.
func TestFilterOpacityAppliesToTheCompositedElement(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		_________
		_ssss____
		_ssss____
		_sssssss_
		____ssss_
		____ssss_
		_________
	`, effectsDocument("9px 7px", `
		.parent { position: relative; filter: opacity(0.5) }
		.a, .b { position: absolute; width: 4px; height: 3px; background: red }
		.b { left: 3px; top: 2px }
	`, `<div class="parent"><div class="a"></div><div class="b"></div></div>`))
}

func TestFilterOpacityZeroAndOne(t *testing.T) {
	testutil.AssertNoLogs(t)
	const css = `div { width: 4px; height: 2px; background: red }`
	t.Run("zero paints nothing", func(t *testing.T) {
		testutil.AssertSameRenderings(t, 0,
			effectsDocument("6px 4px", css, ``),
			effectsDocument("6px 4px", css, `<div style="filter: opacity(0)"></div>`),
			effectsDocument("6px 4px", css, `<div style="filter: opacity(0%) opacity(1)"></div>`),
		)
	})
	t.Run("one paints as without filter", func(t *testing.T) {
		testutil.AssertSameRenderings(t, 0,
			effectsDocument("6px 4px", css, `<div></div>`),
			effectsDocument("6px 4px", css, `<div style="filter: opacity(1)"></div>`),
			effectsDocument("6px 4px", css, `<div style="filter: opacity(250%)"></div>`),
			effectsDocument("6px 4px", css, `<div style="filter: none"></div>`),
		)
	})
}

// The opacities of a filter list, and the opacity property, multiply.
func TestFilterOpacitiesMultiply(t *testing.T) {
	testutil.AssertNoLogs(t)
	const css = `.box { width: 4px; height: 2px; background: blue }`
	testutil.AssertSameRenderings(t, 1,
		effectsDocument("6px 4px", css, `<div class="box" style="opacity: 0.25"></div>`),
		effectsDocument("6px 4px", css, `<div class="box" style="filter: opacity(0.5) opacity(50%)"></div>`),
		effectsDocument("6px 4px", css, `<div class="box" style="opacity: 0.5; filter: opacity(0.5)"></div>`),
		effectsDocument("6px 4px", css, `<div style="filter: opacity(0.5)"><div class="box" style="filter: opacity(0.5)"></div></div>`),
	)
}

// A filter makes a stacking context: a positioned child with a negative
// z-index is painted above the background of the filtered element.
func TestFilterCreatesAStackingContext(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		______
		_BBRR_
		_BBRR_
		______
	`, effectsDocument("6px 4px", `
		.parent { width: 4px; height: 2px; background: red; filter: opacity(1) }
		.child { position: absolute; width: 2px; height: 2px; background: blue; z-index: -1 }
	`, `<div class="parent"><div class="child"></div></div>`))
}

func TestMaskImagePixels(t *testing.T) {
	const box = `div { width: 8px; height: 2px; background: red }`
	for _, tt := range []struct {
		name, pixels, css string
	}{
		{"alpha gradient", `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`, `div { mask-image: linear-gradient(to right, black 50%, transparent 50%) }`},
		{"alpha ignores the colors", `
			__________
			_RRRRRRRR_
			_RRRRRRRR_
			__________
		`, `div { mask-image: linear-gradient(to right, white 50%, black 50%) }`},
		{"luminance", `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`, `div { mask-image: linear-gradient(to right, white 50%, black 50%); mask-mode: luminance }`},
		{"luminance of transparent", `
			__________
			_____RRRR_
			_____RRRR_
			__________
		`, `div { mask: linear-gradient(to right, transparent 50%, white 50%) luminance }`},
		{"radial gradient", `
			__________
			_RRRRRRRR_
			_RRRRRRRR_
			__________
		`, `div { mask-image: radial-gradient(black, black) }`},
		{"size and position", `
			__________
			__________
			___RR_____
			__________
		`, `div { mask: linear-gradient(black, black) 2px 1px / 2px 1px no-repeat }`},
		{"repeat", `
			__________
			_R_R_R_R__
			_R_R_R_R__
			__________
		`, `div { mask-image: linear-gradient(to right, black 50%, transparent 50%); mask-size: 2px 100% }`},
		{"no repeat", `
			__________
			_R________
			_R________
			__________
		`, `div { mask-image: linear-gradient(to right, black 50%, transparent 50%); mask-size: 2px 100%; mask-repeat: no-repeat }`},
		{"origin and clip", `
			__________
			_RRRRRRRR_
			_RRRRRRRR_
			__________
		`, `div { mask-image: linear-gradient(black, black); mask-size: 1px 1px; mask-origin: content-box; mask-clip: padding-box }`},
		{"clip to the content box", `
			__________
			_RRRRRRRR_
			__________
			__________
		`, `div { height: 1px; padding-bottom: 1px; mask: linear-gradient(black, black) content-box }`},
		{"no-clip", `
			__________
			_RRRRRRRR_
			_RRRRRRRR_
			__________
		`, `div { mask: linear-gradient(black, black) no-clip }`},
		{"several layers draw the first one", `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`, `div { mask-image: none, linear-gradient(to right, black 50%, transparent 50%), linear-gradient(black, black) }`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			testutil.AssertPixels(t, tt.pixels, effectsDocument("10px 4px", box+tt.css, `<div></div>`))
			warnings := logs.Warnings()
			if strings.HasPrefix(tt.name, "several layers") {
				if len(warnings) != 1 || !strings.Contains(warnings[0], "Only one layer") {
					t.Errorf("warnings = %q, want one about the other layers", warnings)
				}
			} else if len(warnings) != 0 {
				t.Errorf("unexpected warnings %q", warnings)
			}
		})
	}
}

// alphaStripePNG returns a data URL of a PNG image, w pixels wide and one high,
// opaque black where opaque is set and transparent elsewhere.
func alphaStripePNG(t *testing.T, opaque ...bool) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, len(opaque), 1))
	for x, o := range opaque {
		if o {
			img.Set(x, 0, color.NRGBA{A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestMaskImageWithPNGAlpha(t *testing.T) {
	testutil.AssertNoLogs(t)
	url := alphaStripePNG(t, true, false, true, false)
	testutil.AssertPixels(t, `
		__________
		_RR__RR___
		_RR__RR___
		__________
	`, effectsDocument("10px 4px", `
		div { width: 8px; height: 2px; background: red; image-rendering: pixelated;
		      mask-image: url(`+url+`); mask-size: 100% 100% }
	`, `<div></div>`))
}

func TestMaskImageWithSVG(t *testing.T) {
	testutil.AssertNoLogs(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="2"><rect width="4" height="2"/></svg>`
	url := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	testutil.AssertPixels(t, `
		__________
		_RRRR_____
		_RRRR_____
		__________
	`, effectsDocument("10px 4px", `div { width: 8px; height: 2px; background: red; mask-image: url(`+url+`) }`, `<div></div>`))
}

// A mask image that cannot be loaded counts as a transparent layer, which
// hides the element (CSS Masking 1 §6.1).
func TestMaskImageThatFailsHidesTheElement(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	testutil.AssertPixels(t, `
		__________
		__________
		__________
		__________
	`, effectsDocument("10px 4px", `div { width: 8px; height: 2px; background: red; mask-image: url(data:image/png;base64,AAAA) }`, `<div></div>`))
	if errors := logs.Lines(); len(errors) == 0 {
		t.Error("the failing image is not reported")
	}
}

// The mask applies to the element and its descendants composited
// together, including what overflows the element: the mask image covers the
// border box, the rest is hidden.
func TestMaskAppliesToDescendantsAndHidesOverflow(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_BBBB_____
		_BBBB_____
		__________
	`, effectsDocument("10px 4px", `
		.parent { width: 4px; height: 2px; mask-image: linear-gradient(black, black) }
		.child { width: 8px; height: 2px; background: blue }
	`, `<div class="parent"><div class="child"></div></div>`))
}

// The mask layer follows the transform of the element, and the group of a
// mask inside transformed ancestors still holds the whole page.
func TestMaskFollowsTransforms(t *testing.T) {
	testutil.AssertNoLogs(t)
	const css = `div.m { width: 4px; height: 2px; background: red;
		mask-image: linear-gradient(to right, black 50%, transparent 50%) }`
	testutil.AssertSameRenderings(t, 0,
		effectsDocument("10px 4px", css, `<div class="m" style="margin-left: 3px"></div>`),
		effectsDocument("10px 4px", css, `<div class="m" style="transform: translateX(3px)"></div>`),
		effectsDocument("10px 4px", css, `<div style="transform: translateX(-50px)"><div class="m" style="margin-left: 53px"></div></div>`),
		effectsDocument("10px 4px", css, `<div style="transform: scale(2); transform-origin: 0 0"><div class="m" style="margin-left: 1.5px; width: 2px; height: 1px"></div></div>`),
		// A box laid out off the page and moved on it keeps its mask.
		effectsDocument("10px 4px", css, `<div class="m" style="position: absolute; top: 0; left: 500px; transform: translateX(-497px)"></div>`),
		effectsDocument("10px 4px", css+` div.m { mask-repeat: no-repeat; mask-size: 100% 100% }`, `<div class="m" style="position: absolute; top: 0; left: 500px; transform: translateX(-497px)"></div>`),
	)
}

// Each fragment of an element split between pages is masked like its
// background is painted.
func TestMaskOfAnElementSplitBetweenPages(t *testing.T) {
	testutil.AssertNoLogs(t)
	const css = `div { width: 4px } p { height: 1px; margin: 0 }`
	const lines = `<p></p><p></p><p></p><p></p><p></p><p></p><p></p><p></p>`
	testutil.AssertSameRenderings(t, 0,
		effectsDocument("6px 6px", css, `<div style="background: linear-gradient(red 50%, transparent 50%)">`+lines+`</div>`),
		effectsDocument("6px 6px", css, `<div style="background: red; mask-image: linear-gradient(black 50%, transparent 50%)">`+lines+`</div>`),
	)
	pages := rendertest.Pages(t, effectsDocument("6px 6px", css, `<div style="mask-image: linear-gradient(black, black)">`+lines+`</div>`))
	if len(pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pages))
	}
	for i, page := range pages {
		if len(page.Masks) != 1 {
			t.Errorf("page %d has %d masks, want 1", i+1, len(page.Masks))
		}
	}
}

// Many masks on a page: the boxes after the limit are drawn without their
// mask, with a single warning.
func TestMaskLimitPerPage(t *testing.T) {
	var body strings.Builder
	for range layout.MaxPageMasks + 10 {
		body.WriteString(`<span></span>`)
	}
	logs := testutil.CaptureLogs(t)
	pdf := rendertest.PDF(t, effectsDocument("10px 4px",
		`span { mask-image: linear-gradient(black, black) }`, body.String()))
	warnings := logs.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "masks on a page") {
		t.Errorf("warnings = %q, want one about the masks of the page", warnings)
	}
	if n := bytes.Count(pdf, []byte("/SMask <<")) + bytes.Count(pdf, []byte("/SMask\n<<")); n > layout.MaxPageMasks {
		t.Errorf("%d soft masks, want at most %d", n, layout.MaxPageMasks)
	}
}

// Nested filters and masks deeper than the limit are left out with a
// warning, so that readers do not composite deeper groups.
func TestEffectDepthIsLimited(t *testing.T) {
	const depth = 3 * draw.MaxEffectDepth
	body := strings.Repeat(`<div style="filter: opacity(0.99)">`, depth) + "a" + strings.Repeat(`</div>`, depth)
	logs := testutil.CaptureLogs(t)
	pdf := rendertest.PDF(t, effectsDocument("10px 4px", ``, body))
	warnings := logs.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "levels deep") {
		t.Errorf("warnings = %q, want one about the depth", warnings)
	}
	if n := bytes.Count(pdf, []byte("/Subtype /Form")); n > draw.MaxEffectDepth+1 {
		t.Errorf("%d forms, want at most %d", n, draw.MaxEffectDepth+1)
	}
}
