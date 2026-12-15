package pdfgen_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestPDFA4uIdentificationHasNoConformance(t *testing.T) {
	testutil.AssertNoLogs(t)
	for variant, want := range map[string]string{
		"pdf/a-4u": "",
		"pdf/a-4e": `pdfaid:conformance="E"`,
		"pdf/a-4f": `pdfaid:conformance="F"`,
		"pdf/a-3u": `pdfaid:conformance="U"`,
		"pdf/a-2b": `pdfaid:conformance="B"`,
	} {
		opts := pdfgen.Options{PDFVariant: pdfgen.PDFVariant(variant)}
		if variant == "pdf/a-4f" {
			opts.Attachments = []*pdfgen.Attachment{pdfgen.AttachmentFromString("data")}
		}
		out := writeFakePDF(t, fakeHTML(t, `<html lang=en>test`), opts)
		if !bytes.Contains(out, []byte("pdfaid:part=")) {
			t.Errorf("%s: no PDF/A identification", variant)
		}
		has := bytes.Contains(out, []byte("pdfaid:conformance"))
		switch {
		case want == "" && has:
			t.Errorf("%s: the identification has a conformance", variant)
		case want != "" && !bytes.Contains(out, []byte(want)):
			t.Errorf("%s: the identification has no %s", variant, want)
		}
	}
}

func interpolatedImagePDF(t *testing.T, variant string) []byte {
	t.Helper()
	h, err := pdfgen.HTMLFromString(`<html lang=en><img src="pattern.png" alt="pattern">`,
		pdfgen.WithBaseURL(testutil.ResourceURL(t, "pattern.png")))
	if err != nil {
		t.Fatal(err)
	}
	return writeFakePDF(t, h, pdfgen.Options{PDFVariant: pdfgen.PDFVariant(variant)})
}

func TestPDFAImagesAreNotInterpolated(t *testing.T) {
	for _, variant := range []string{"pdf/a-1b", "pdf/a-2b", "pdf/a-3u", "pdf/a-4u", "pdf/a-4e", "pdf/a-4f"} {
		out := interpolatedImagePDF(t, variant)
		if !bytes.Contains(out, []byte("/Subtype /Image")) {
			t.Fatalf("%s: no image in the file", variant)
		}
		if bytes.Contains(out, []byte("/Interpolate true")) {
			t.Errorf("%s: an image is interpolated", variant)
		}
	}
}

func TestImagesAreInterpolatedOutsidePDFA(t *testing.T) {
	for _, variant := range []string{"", "pdf/ua-1", "pdf/x-3"} {
		if out := interpolatedImagePDF(t, variant); !bytes.Contains(out, []byte("/Interpolate true")) {
			t.Errorf("variant %q: no interpolated image", variant)
		}
	}
}

func TestPDFA4fWithoutAttachmentsWarns(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	writeFakePDF(t, fakeHTML(t, `<html lang=en>test`), pdfgen.Options{PDFVariant: "pdf/a-4f"})
	warnings := logs.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "PDF/A-4f") || !strings.Contains(warnings[0], "embedded file") {
		t.Errorf("warnings = %q, want one about PDF/A-4f without embedded files", warnings)
	}
}

func TestPDFA4fWithAttachmentsAndOtherVariantsDoNotWarn(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	h := fakeHTML(t, `<html lang=en>test`)
	writeFakePDF(t, h, pdfgen.Options{
		PDFVariant:  "pdf/a-4f",
		Attachments: []*pdfgen.Attachment{pdfgen.AttachmentFromString("data")},
	})
	for _, variant := range []string{"pdf/a-4e", "pdf/a-4u", "pdf/a-3b"} {
		writeFakePDF(t, h, pdfgen.Options{PDFVariant: pdfgen.PDFVariant(variant)})
	}
	if warnings := logs.Warnings(); len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestPDFA1MasksAreLeftOutWithAWarning(t *testing.T) {
	for name, html := range map[string]string{
		"mask-border": `<html lang=en><div style="width:100px;height:60px;background:red;` +
			`mask-border:linear-gradient(to right,black 50%,transparent 50%) 0 / 0"></div>`,
		"svg mask": `<html lang=en><svg width="100" height="100"><mask id="m">` +
			`<rect width="50" height="100" fill="white"/></mask>` +
			`<rect width="100" height="100" fill="blue" mask="url(#m)"/></svg>`,
		"svg alpha mask": `<html lang=en><svg width="100" height="100"><mask id="m" mask-type="alpha">` +
			`<rect width="50" height="100"/></mask>` +
			`<rect width="100" height="100" fill="blue" mask="url(#m)"/></svg>`,
	} {
		for _, variant := range []string{"pdf/a-1b", "pdf/x-3"} {
			logs := testutil.CaptureLogs(t)
			out := writeFakePDF(t, fakeHTML(t, html), pdfgen.Options{PDFVariant: pdfgen.PDFVariant(variant)})
			if bytes.Contains(bytes.ReplaceAll(out, []byte("/SMask /None"), nil), []byte("/SMask")) {
				t.Errorf("%s, %s: the file has a soft mask", name, variant)
			}
			warnings := logs.Warnings()
			if len(warnings) != 1 || !strings.Contains(warnings[0], "masks need transparency") {
				t.Errorf("%s, %s: warnings = %q, want one about masks", name, variant, warnings)
			}
		}
	}
}
