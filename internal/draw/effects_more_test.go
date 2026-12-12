package draw_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// solidPNG returns a data URL of a PNG image of size w by h filled with c.
func solidPNG(t *testing.T, c color.NRGBA, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// In alpha mode the mask reads the alpha channel of the image, so an opaque
// black image reveals the element; in luminance mode it reads the luminance,
// so black hides it and white reveals it (CSS Masking 1 §6.1).
func TestMaskModeReadsAlphaOrLuminanceOfAnImage(t *testing.T) {
	black := solidPNG(t, color.NRGBA{A: 255}, 8, 2)
	white := solidPNG(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 8, 2)
	const box = `div { width: 8px; height: 2px; background: red; mask-size: 100% 100% }`
	for _, tt := range []struct {
		name, pixels, url, mode string
	}{
		{"alpha of opaque black reveals", `
			__________
			_RRRRRRRR_
			_RRRRRRRR_
			__________
		`, black, "alpha"},
		{"luminance of opaque black hides", `
			__________
			__________
			__________
			__________
		`, black, "luminance"},
		{"luminance of opaque white reveals", `
			__________
			_RRRRRRRR_
			_RRRRRRRR_
			__________
		`, white, "luminance"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			testutil.AssertPixels(t, tt.pixels, effectsDocument("10px 4px",
				box+` div { mask-image: url(`+tt.url+`); mask-mode: `+tt.mode+` }`, `<div></div>`))
		})
	}
}

// A filter and a mask on the same element are applied one after the other to
// the composited element: the alpha of the filter and of the mask both count.
func TestFilterAndMaskCombine(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_ssss_____
		_ssss_____
		__________
	`, effectsDocument("10px 4px", `div {
		width: 8px; height: 2px; background: red;
		filter: opacity(0.5);
		mask-image: linear-gradient(to right, black 50%, transparent 50%)
	}`, `<div></div>`))
}

// A filter on the root element applies to everything it contains.
func TestFilterOnTheRootElement(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_ssss_____
		_ssss_____
		__________
	`, effectsDocument("10px 4px", `
		html { filter: opacity(0.5) }
		div { width: 4px; height: 2px; background: red }
	`, `<div></div>`))
}

// A mask on an inline-level box applies like one on a block.
func TestMaskOnAnInlineBox(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_RRRR_____
		_RRRR_____
		__________
	`, effectsDocument("10px 4px", `
		p { margin: 0; font-size: 2px; line-height: 2px }
		span { padding: 0 4px; background: red;
		       mask-image: linear-gradient(to right, black 50%, transparent 50%) }
	`, `<p><span></span></p>`))
}

// mask-composite other than add is not drawn: the first layer is used as for
// the initial value, without changing the result.
func TestMaskCompositeIsIgnored(t *testing.T) {
	testutil.AssertNoLogs(t)
	const pixels = `
		__________
		_RRRR_____
		_RRRR_____
		__________
	`
	const mask = `mask-image: linear-gradient(to right, black 50%, transparent 50%)`
	testutil.AssertPixels(t, pixels, effectsDocument("10px 4px",
		`div { width: 8px; height: 2px; background: red; `+mask+` }`, `<div></div>`))
	testutil.AssertSameRenderings(t, 0,
		effectsDocument("10px 4px", `div { width: 8px; height: 2px; background: red; `+mask+` }`, `<div></div>`),
		effectsDocument("10px 4px", `div { width: 8px; height: 2px; background: red; `+mask+`; mask-composite: subtract }`, `<div></div>`),
		effectsDocument("10px 4px", `div { width: 8px; height: 2px; background: red; mask: linear-gradient(to right, black 50%, transparent 50%) subtract }`, `<div></div>`),
	)
}
