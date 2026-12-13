package draw_test

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// Two mask layers over an 8×2 box: left covers the columns 0 to 3 and
// middle the columns 2 to 5.
const (
	maskLeft   = `linear-gradient(to right, black 50%, transparent 50%)`
	maskMiddle = `linear-gradient(to right, transparent 25%, black 25%, black 75%, transparent 75%)`
	maskBox    = `div { width: 8px; height: 2px; background: red }`
)

// Each mask layer is composited with the layers below it by its
// mask-composite operator (CSS Masking 1 §6.9).
func TestMaskCompositeOperators(t *testing.T) {
	for _, tt := range []struct {
		name, css, pixels string
	}{
		{"add", `mask-image: ` + maskLeft + `, ` + maskMiddle, `
			__________
			_RRRRRR___
			_RRRRRR___
			__________
		`},
		{"subtract", `mask-image: ` + maskLeft + `, ` + maskMiddle + `; mask-composite: subtract`, `
			__________
			_RR_______
			_RR_______
			__________
		`},
		{"subtract the other way", `mask-image: ` + maskMiddle + `, ` + maskLeft + `; mask-composite: subtract`, `
			__________
			_____RR___
			_____RR___
			__________
		`},
		{"intersect", `mask-image: ` + maskLeft + `, ` + maskMiddle + `; mask-composite: intersect`, `
			__________
			___RR_____
			___RR_____
			__________
		`},
		{"exclude", `mask-image: ` + maskLeft + `, ` + maskMiddle + `; mask-composite: exclude`, `
			__________
			_RR__RR___
			_RR__RR___
			__________
		`},
		{"shorthand", `mask: ` + maskLeft + ` exclude, ` + maskMiddle, `
			__________
			_RR__RR___
			_RR__RR___
			__________
		`},
		{"the operator of the bottom layer is unused", `mask-image: ` + maskLeft + `, ` + maskMiddle + `; mask-composite: add, intersect`, `
			__________
			_RRRRRR___
			_RRRRRR___
			__________
		`},
		{"three layers", `mask-image: linear-gradient(black, black), ` + maskLeft + `, ` + maskMiddle + `; mask-composite: intersect, exclude`, `
			__________
			_RR__RR___
			_RR__RR___
			__________
		`},
		{"layers per mode", `mask-image: linear-gradient(to right, white 50%, black 50%), ` + maskMiddle + `; mask-mode: luminance, alpha; mask-composite: intersect`, `
			__________
			___RR_____
			___RR_____
			__________
		`},
		{"layers per size", `mask-image: ` + maskLeft + `, ` + maskLeft + `; mask-size: 4px 100%; mask-position: 0 0, 4px 0; mask-repeat: no-repeat; mask-composite: add`, `
			__________
			_RR__RR___
			_RR__RR___
			__________
		`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			testutil.AssertPixels(t, tt.pixels, effectsDocument("10px 4px", maskBox+`div { `+tt.css+` }`, `<div></div>`))
		})
	}
}

// A layer of none is a transparent layer: it changes nothing that is added
// to it, and leaves nothing of what is intersected with it.
func TestMaskNoneLayersAreTransparent(t *testing.T) {
	testutil.AssertNoLogs(t)
	empty := `
		__________
		__________
		__________
		__________
	`
	left := `
		__________
		_RRRR_____
		_RRRR_____
		__________
	`
	for _, tt := range []struct{ css, pixels string }{
		{`mask-image: none, ` + maskLeft, left},
		{`mask-image: ` + maskLeft + `, none`, left},
		{`mask-image: none, ` + maskLeft + `; mask-composite: exclude`, left},
		{`mask-image: none, ` + maskLeft + `; mask-composite: intersect`, empty},
		{`mask-image: none, ` + maskLeft + `; mask-composite: subtract`, empty},
		{`mask-image: ` + maskLeft + `, none; mask-composite: intersect`, empty},
		{`mask-image: ` + maskLeft + `, none; mask-composite: subtract`, left},
	} {
		t.Run(tt.css, func(t *testing.T) {
			testutil.AssertPixels(t, tt.pixels, effectsDocument("10px 4px", maskBox+`div { `+tt.css+` }`, `<div></div>`))
		})
	}
}

// One drawn layer is drawn as a single soft mask, whatever the operators.
func TestMaskOneLayerIsASingleSoftMask(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertSameRenderings(t, 0,
		effectsDocument("10px 4px", maskBox+`div { mask-image: `+maskLeft+` }`, `<div></div>`),
		effectsDocument("10px 4px", maskBox+`div { mask-image: none, `+maskLeft+`, none }`, `<div></div>`),
		effectsDocument("10px 4px", maskBox+`div { mask-image: `+maskLeft+`; mask-composite: subtract }`, `<div></div>`),
	)
}

// Long lists of mask layers are cut, with a warning.
func TestMaskLayersAreBounded(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	list := strings.Repeat(maskLeft+", ", 200) + maskLeft
	testutil.AssertPixels(t, `
		__________
		_RRRR_____
		_RRRR_____
		__________
	`, effectsDocument("10px 4px", maskBox+`div { mask-image: `+list+`; mask-composite: intersect }`, `<div></div>`))
	if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "mask layers") {
		t.Errorf("warnings = %q, want one about the mask layers", w)
	}
}

// mask-border masks the element and its descendants with the nine parts of
// its image (CSS Masking 1 §7).
func TestMaskBorderPixels(t *testing.T) {
	for _, tt := range []struct{ name, css, pixels string }{
		{"fill keeps the middle", `mask-border: ` + maskLeft + ` 0 fill / 0`, `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`},
		{"the middle is opaque without fill", `mask-border: ` + maskLeft + ` 0 / 0`, `
			__________
			_RRRRRRRR_
			_RRRRRRRR_
			__________
		`},
		{"the middle is opaque inside the edges", `mask-border: linear-gradient(transparent, transparent) 1 / 0 1px`, `
			__________
			__RRRRRR__
			__RRRRRR__
			__________
		`},
		{"edges", `mask-border: linear-gradient(black, black) 1 / 1px`, `
			__________
			_RRRRRRRR_
			_RRRRRRRR_
			__________
		`},
		{"luminance", `mask-border: linear-gradient(to right, white 50%, black 50%) 0 fill / 0 luminance`, `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`},
		{"with mask-image", `mask-border: ` + maskLeft + ` 0 fill / 0; mask-image: ` + maskMiddle, `
			__________
			___RR_____
			___RR_____
			__________
		`},
		{"descendants", `mask-border: ` + maskLeft + ` 0 fill / 0; background: none } div div { width: 8px; height: 2px; background: blue`, `
			__________
			_BBBB_____
			_BBBB_____
			__________
		`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			body := `<div></div>`
			if tt.name == "descendants" {
				body = `<div><div></div></div>`
			}
			testutil.AssertPixels(t, tt.pixels, effectsDocument("10px 4px", maskBox+`div { `+tt.css+` }`, body))
		})
	}
}

// mask-image: url(#id) draws the content of an SVG mask element of the
// document (CSS Masking 1 §6.1, §8).
func TestMaskElementReference(t *testing.T) {
	const hidden = `<svg width="0" height="0" style="position: absolute">`
	for _, tt := range []struct{ name, css, mask, pixels string }{
		{"luminance", ``, `<mask id="m"><rect width="4" height="2" fill="white"/><rect x="4" width="4" height="2" fill="black"/></mask>`, `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`},
		{"mask-type alpha", ``, `<mask id="m" style="mask-type: alpha"><rect width="4" height="2" fill="black"/></mask>`, `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`},
		{"mask-type attribute", ``, `<mask id="m" mask-type="alpha"><rect x="4" width="4" height="2" fill="black"/></mask>`, `
			__________
			_____RRRR_
			_____RRRR_
			__________
		`},
		{"mask-type from the style sheet", `} mask { mask-type: alpha`, `<mask id="m"><rect width="4" height="2" fill="black"/></mask>`, `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`},
		{"mask-type from the style sheet wins", `} mask { mask-type: luminance`, `<mask id="m" mask-type="alpha"><rect width="8" height="2" fill="black"/><rect width="4" height="2" fill="white"/></mask>`, `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`},
		{"transformed box", `transform: translateX(2px)`, `<mask id="m"><rect width="4" height="2" fill="white"/></mask>`, `
			__________
			___RRRR___
			___RRRR___
			__________
		`},
		{"scaled box", `transform: scaleX(.5); transform-origin: 0 0`, `<mask id="m"><rect width="4" height="2" fill="white"/></mask>`, `
			__________
			_RR_______
			_RR_______
			__________
		`},
		{"mask-mode overrides mask-type", `mask-mode: luminance`, `<mask id="m" mask-type="alpha"><rect width="8" height="2" fill="black"/><rect width="4" height="2" fill="white"/></mask>`, `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`},
		{"object bounding box content", ``, `<mask id="m" maskContentUnits="objectBoundingBox"><rect width=".5" height="1" fill="white"/></mask>`, `
			__________
			_RRRR_____
			_RRRR_____
			__________
		`},
		{"object bounding box percentages", ``, `<mask id="m" maskContentUnits="objectBoundingBox"><rect x="25%" width="50%" height="100%" fill="white"/></mask>`, `
			__________
			___RRRR___
			___RRRR___
			__________
		`},
		{"mask region", ``, `<mask id="m" x="0" y="0" width=".25" height="1"><rect width="8" height="2" fill="white"/></mask>`, `
			__________
			_RR_______
			_RR_______
			__________
		`},
		{"user space region", ``, `<mask id="m" maskUnits="userSpaceOnUse" x="6" y="0" width="2" height="2"><rect width="8" height="2" fill="white"/></mask>`, `
			__________
			_______RR_
			_______RR_
			__________
		`},
		{"composited with an image", `mask-composite: intersect`, `<mask id="m"><rect width="4" height="2" fill="white"/></mask>`, `
			__________
			___RR_____
			___RR_____
			__________
		`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			image := `url(#m)`
			if strings.HasPrefix(tt.name, "composited") {
				image += `, ` + maskMiddle
			}
			testutil.AssertPixels(t, tt.pixels, effectsDocument("10px 4px",
				maskBox+`div { mask-image: `+image+`; `+tt.css+` }`,
				hidden+tt.mask+`</svg><div></div>`))
		})
	}
}

// A mask element in an svg element that is not displayed is drawn all the
// same: mask elements are never displayed on their own.
func TestMaskElementInAHiddenSVG(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_RRRR_____
		_RRRR_____
		__________
	`, effectsDocument("10px 4px", maskBox+`div { mask-image: url(#m) }`,
		`<svg style="display: none"><mask id="m"><rect width="4" height="2" fill="white"/></mask></svg><div></div>`))
}

// A reference to a missing element, or to an element that is not a mask,
// is a transparent layer that hides the element, with a warning.
func TestMaskElementReferenceThatIsNotAMask(t *testing.T) {
	for _, body := range []string{
		`<div></div>`,
		`<svg width="0" height="0" style="position: absolute"><rect id="m" width="8" height="2"/></svg><div></div>`,
		`<p id="m"></p><div></div>`,
	} {
		t.Run(body, func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			testutil.AssertPixels(t, `
				__________
				__________
				__________
				__________
			`, effectsDocument("10px 4px", maskBox+`div { mask-image: url(#m) }`, body))
			if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "#m") {
				t.Errorf("warnings = %q, want one about #m", w)
			}
		})
	}
}

// The mask border of a box masks that box only, not its siblings and what
// follows it.
func TestMaskBorderMasksItsBoxOnly(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_RRRR_____
		_BBBBBBBB_
		__________
	`, effectsDocument("10px 4px", `
		div { width: 8px; height: 1px; background: red }
		.m { mask-border: `+maskLeft+` 0 fill / 0 }
		.b { background: blue }
		span { display: inline-block; width: 2px; height: 1px; background: blue }
	`, `<div class="m"></div><div class="b"></div>`))
	testutil.AssertPixels(t, `
		__________
		_RRRR_____
		_BBBBBBBB_
		__________
	`, effectsDocument("10px 4px", `
		div { width: 8px; height: 1px; background: red }
		.m { mask-border: `+maskLeft+` 0 fill / 0 }
		.b { background: blue }
		.o { height: auto; background: none }
	`, `<div class="o"><div class="m"></div><div class="b"></div></div>`))
}

// The mask border applies to the inline content of the box, and only to
// it.
func TestMaskBorderMasksInlineContent(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_BBBB_____
		_BBBBBBBB_
		__________
	`, effectsDocument("10px 4px", `
		div { width: 8px; height: 1px; line-height: 1px; font-size: 1px }
		.m { mask-border: `+maskLeft+` 0 fill / 0 }
		span { display: inline-block; width: 8px; height: 1px; background: blue; vertical-align: top }
	`, `<div class="m"><span></span></div><div><span></span></div>`))
}

// mask-border makes a stacking context: its positioned descendants are
// masked too, as is what overflows the box.
func TestMaskBorderMasksPositionedDescendants(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_BBBB_____
		__________
		__________
	`, effectsDocument("10px 4px", `
		div { width: 8px; height: 1px }
		.m { mask-border: `+maskLeft+` 0 fill / 0 }
		.p { position: relative; height: 2px; background: blue }
	`, `<div class="m"><div class="p"></div></div>`))
}

// The mask border of a box does not mask the positioned boxes that follow
// it.
func TestMaskBorderDoesNotMaskFollowingContexts(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_RRRR_____
		_BBBBBBBB_
		__________
	`, effectsDocument("10px 4px", `
		div { width: 8px; height: 1px; background: red }
		.m { mask-border: `+maskLeft+` 0 fill / 0 }
		.p { position: relative; background: blue }
	`, `<div class="m"></div><div class="p"></div>`))
}
