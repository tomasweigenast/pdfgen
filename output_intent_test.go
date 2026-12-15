package pdfgen_test

import (
	"bytes"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestOutputIntentOfSRGBEmbedsTheProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := fromString(t, `<div style="color: red">test`)
	out := render(t, h, pdfgen.Options{UncompressedPDF: true, OutputIntent: "srgb"})
	if !bytes.Contains(out, []byte("sRGB")) {
		t.Error("PDF does not embed the sRGB profile")
	}
	if !bytes.Contains(out, []byte("/OutputIntents")) {
		t.Error("PDF has no output intent")
	}
}

func TestOutputIntentFromDeclaredCMYKProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := fromString(t, `<style>@color-profile device-cmyk { src: url(`+testutil.ResourceURL(t, "cmyk.icc")+
		`); components: c, m, y, k }</style><div style="color: device-cmyk(1 0 0 0)">test`,
		pdfgen.WithBaseURL(testutil.ResourceURL(t, "")))
	out := render(t, h, pdfgen.Options{UncompressedPDF: true})
	if !bytes.Contains(out, []byte("/OutputIntents")) {
		t.Error("PDF has no output intent")
	}
}

func TestOutputIntentWithoutProfileIsLeftOut(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := fromString(t, `<div style="color: device-cmyk(1 0 0 0)">test`)
	out := render(t, h, pdfgen.Options{UncompressedPDF: true, OutputIntent: "device-cmyk"})
	if bytes.Contains(out, []byte("/OutputIntents")) {
		t.Error("PDF has an output intent without a profile")
	}
}
