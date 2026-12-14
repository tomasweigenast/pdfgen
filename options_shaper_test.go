package pdfgen_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
)

func TestShaperConstants(t *testing.T) {
	if pdfgen.ShaperAuto != "" || pdfgen.ShaperHarfBuzz != "harfbuzz" || pdfgen.ShaperGoText != "gotext" {
		t.Errorf("constants = %q, %q, %q", pdfgen.ShaperAuto, pdfgen.ShaperHarfBuzz, pdfgen.ShaperGoText)
	}
}

func TestShaperOptionRenders(t *testing.T) {
	for _, s := range []pdfgen.Shaper{pdfgen.ShaperAuto, pdfgen.ShaperGoText, pdfgen.ShaperHarfBuzz} {
		t.Run(string(s), func(t *testing.T) {
			h := fakeHTML(t, `<p>Hello, world`)
			_, err := h.Render(pdfgen.Options{Shaper: s})
			if s == pdfgen.ShaperHarfBuzz && !harfbuzz.Available() {
				var ie *pdfgen.InputError
				if !errors.As(err, &ie) || !strings.Contains(err.Error(), "harfbuzz") || !strings.Contains(err.Error(), "cgo") {
					t.Fatalf("error = %v, want an *InputError that explains harfbuzz needs cgo", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
		})
	}
}

func TestShaperUnknown(t *testing.T) {
	h := fakeHTML(t, `<p>x`)
	_, err := h.Render(pdfgen.Options{Shaper: "icu"})
	if err == nil || !strings.Contains(err.Error(), `"icu"`) || !strings.Contains(err.Error(), "gotext") {
		t.Errorf("error = %v, want one that names the value and the choices", err)
	}
	var ie *pdfgen.InputError
	if !errors.As(err, &ie) || ie.Option != "Shaper" {
		t.Errorf("error = %#v, want an *InputError for Shaper", err)
	}
	// The one-step functions validate too.
	var out bytes.Buffer
	if err := h.WritePDF(&out, pdfgen.Options{Shaper: "icu"}); err == nil {
		t.Error("WritePDF with an unknown shaper: want an error")
	}
}

func TestShaperDeterministic(t *testing.T) {
	const page = `<p>Office affinity, fi ffl. Hello, world! <p style="font-size:30px">AVA To`
	for _, s := range []pdfgen.Shaper{pdfgen.ShaperAuto, pdfgen.ShaperGoText} {
		t.Run(string(s), func(t *testing.T) {
			a := writeFakePDF(t, fakeHTML(t, page), pdfgen.Options{Shaper: s})
			b := writeFakePDF(t, fakeHTML(t, page), pdfgen.Options{Shaper: s})
			if !bytes.Equal(a, b) {
				t.Error("two renderings with the same options differ")
			}
		})
	}
}
