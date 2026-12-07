package pdf_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestColorSpacesWithICCOutputIntent(t *testing.T) {
	testutil.AssertNoLogs(t)
	shading := writePDF(t, `<style>html { background: linear-gradient(red, blue) }</style>`,
		pdf.Options{OutputIntent: "srgb"})
	group := writePDF(t, `<div style="width: 1px; height: 1px; background: red; opacity: .5"></div>`,
		pdf.Options{OutputIntent: "srgb"})

	profile := `\[/ICCBased \d+ 0 R\]`
	if !regexp.MustCompile(`/ShadingType 2/ColorSpace ` + profile).Match(shading) {
		t.Error("shading does not use the ICC color space of the output intent")
	}
	if !regexp.MustCompile(`/Group <<[^>]+/CS ` + profile).Match(group) {
		t.Error("transparency group does not use the ICC color space of the output intent")
	}
}

const cmykProfileStyle = `<style>@color-profile device-cmyk { src: url(cmyk.icc); components: c, m, y, k }</style>`

func TestOutputIntentOfSRGB(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<div style="color: red">test`, pdf.Options{OutputIntent: "srgb"})
	for _, want := range []string{`/OutputIntents`, `/S /GTS_PDFX`, `/DestOutputProfile`, `/N 3`, `/srgb [/ICCBased`} {
		if !bytes.Contains(out, []byte(want)) && !bytes.Contains(out, []byte(strings.ReplaceAll(want, " /", "/"))) {
			t.Errorf("PDF has no %q", want)
		}
	}
	if !bytes.Contains(out, []byte("sRGB")) {
		t.Error("PDF does not embed the sRGB profile")
	}
}

func TestOutputIntentWithoutProfilesIsOmitted(t *testing.T) {
	testutil.AssertNoLogs(t)
	for _, intent := range []string{"", "device-cmyk", "--unknown"} {
		out := writePDF(t, `<div style="color: red">test`, pdf.Options{OutputIntent: intent})
		if bytes.Contains(out, []byte("/OutputIntents")) {
			t.Errorf("intent %q: PDF has output intents without a profile", intent)
		}
	}
}

func TestDeclaredCMYKProfileIsTheOutputIntent(t *testing.T) {
	testutil.AssertNoLogs(t)
	for _, intent := range []string{"", "device-cmyk"} {
		out := writePDF(t, cmykProfileStyle+`<div style="color: device-cmyk(1 0 0 0)">test`,
			pdf.Options{OutputIntent: intent})
		for _, want := range []string{"/OutputIntents", "/N 4", "/device-cmyk [/ICCBased"} {
			if !bytes.Contains(out, []byte(want)) {
				t.Errorf("intent %q: PDF has no %q", intent, want)
			}
		}
	}
}

func TestProfileStreamIsWrittenOnce(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, cmykProfileStyle+`
		<div style="width: 1px; height: 1px; background: device-cmyk(1 0 0 0); opacity: .5"></div>
		<div style="width: 1px; height: 1px; background: linear-gradient(red, blue); opacity: .5"></div>`,
		pdf.Options{OutputIntent: "device-cmyk"})
	if n := bytes.Count(out, []byte("/N 4")); n != 1 {
		t.Errorf("profile stream is written %d times, want once", n)
	}
	if n := bytes.Count(out, []byte("/DestOutputProfile")); n != 1 {
		t.Errorf("PDF has %d output profiles, want one", n)
	}
	if !regexp.MustCompile(`/Group <<[^>]+/CS \[/ICCBased \d+ 0 R\]`).Match(out) {
		t.Error("groups do not use the ICC space of the declared profile")
	}
}

func TestOutputIntentChoosesTheNamedProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<style>
		@color-profile device-cmyk { src: url(cmyk.icc); components: c, m, y, k }
		@color-profile --other { src: url(cmyk.icc); components: c, m, y, k }
	</style><div>test`, pdf.Options{OutputIntent: "--other"})
	other := regexp.MustCompile(`/--other \[/ICCBased (\d+) 0 R\]`).FindSubmatch(out)
	intent := regexp.MustCompile(`/DestOutputProfile (\d+) 0 R`).FindSubmatch(out)
	if other == nil || intent == nil || !bytes.Equal(other[1], intent[1]) {
		t.Errorf("output intent profile %q is not that of --other, %q", intent, other)
	}
}
