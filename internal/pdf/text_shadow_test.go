package pdf_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

const textShadowSource = `<html lang="en"><style>
	p { font-size: 20px }
	.shadow { text-shadow: 2px 2px red, -1px -1px rgba(0, 0, 255, 0.5) }
	.decorated { text-decoration: underline; text-shadow: 1px 1px green }
	.blurred { text-shadow: 1px 1px 4px red, 0 0 2px blue }
</style>
<p class="shadow">Shadowed words</p>
<p class="decorated">Underlined words</p>
<p class="blurred">Blurred words</p>
<p>Plain words</p>`

// The text of a shadow is not extracted with the text it repeats.
func TestTextShadowIsNotExtracted(t *testing.T) {
	path := testutil.PopplerPdftotext(t)
	testutil.AssertNoLogs(t)
	for _, variant := range []string{"", "pdf/ua-1"} {
		t.Run("variant "+variant, func(t *testing.T) {
			out := writePDF(t, textShadowSource, pdf.Options{Variant: variant})
			file := filepath.Join(t.TempDir(), "shadow.pdf")
			if err := os.WriteFile(file, out, 0o600); err != nil {
				t.Fatal(err)
			}
			text, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
			if err != nil {
				t.Fatalf("pdftotext: %v\n%s", err, text)
			}
			got := strings.Fields(string(text))
			want := []string{"Shadowed", "words", "Underlined", "words", "Blurred", "words", "Plain", "words"}
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("extracted text = %q, want %q", got, want)
			}
		})
	}
}

// In tagged content, the shadows are an artifact drawn before the marked
// content of the text, not nested in it.
func TestTextShadowIsAnArtifactBeforeTheTaggedText(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<html lang="en"><p style="text-shadow: 1px 1px red">abc`, pdf.Options{Variant: "pdf/ua-1"})
	artifact := bytes.Index(out, []byte("/Artifact\nBMC\n/Span\n<</ActualText ()>>\nBDC"))
	text := bytes.Index(out, []byte("/Span\n<</MCID 0>>\nBDC"))
	if artifact < 0 || text < 0 {
		t.Fatalf("artifact at %d, tagged text at %d, want both", artifact, text)
	}
	if end := bytes.Index(out[artifact:], []byte("EMC\nEMC\n")); artifact > text || end < 0 || artifact+end > text {
		t.Errorf("the shadow artifact is not closed before the tagged text")
	}
}

// PDF/A-1, PDF/X-1a and PDF/X-3 forbid transparency: transparent shadows
// are left out with a warning, opaque ones are kept. Later parts keep both.
func TestTextShadowTransparencyByStandard(t *testing.T) {
	const source = `<html lang="en"><p style="text-shadow: 1px 1px rgba(255, 0, 0, 0.5), 2px 2px lime">a</p><p style="text-shadow: 1px 1px rgba(0, 0, 255, 0.25)">b`
	for _, variant := range []string{"pdf/a-1b", "pdf/a-1a", "pdf/x-1a", "pdf/x-3"} {
		logs := testutil.CaptureLogs(t)
		out := writePDF(t, source, pdf.Options{Variant: variant})
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "transparency") {
			t.Errorf("%s warnings = %q, want one about the transparent shadows", variant, w)
		}
		assertLacks(t, out, "/ca 0.5", "/ca 0.25")
		if !bytes.Contains(out, []byte("\n0 1 0 rg\n")) && !bytes.Contains(out, []byte("\n1 0 1 0 k\n")) {
			t.Errorf("%s lacks the opaque shadow", variant)
		}
	}

	for _, variant := range []string{"pdf/a-2b", "pdf/a-3b", "pdf/a-4u", "pdf/x-4"} {
		logs := testutil.CaptureLogs(t)
		out := writePDF(t, source, pdf.Options{Variant: variant})
		if w := logs.Warnings(); len(w) != 0 {
			t.Errorf("%s warnings = %q, want none", variant, w)
		}
		assertContains(t, out, []byte("/ca 0.5"), []byte("/ca 0.25"))
	}
}

// A shadow whose color is currentcolor takes the alpha of the color property:
// the transparency policy applies to it too.
func TestTextShadowTransparencyOfCurrentColorByStandard(t *testing.T) {
	const source = `<html lang="en"><p style="color: rgba(255, 0, 0, 0.5); text-shadow: 1px 1px, 2px 2px lime">a</p><p style="color: red; text-shadow: 1px 1px">b`
	for _, variant := range []string{"pdf/a-1b", "pdf/a-1a", "pdf/x-1a", "pdf/x-3"} {
		logs := testutil.CaptureLogs(t)
		out := writePDF(t, source, pdf.Options{Variant: variant})
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "transparency") {
			t.Errorf("%s warnings = %q, want one about the transparent shadow", variant, w)
		}
		// The transparent shadow of "a" is left out; its text, its opaque
		// shadow and the text and shadow of "b" are drawn.
		if n := bytes.Count(out, []byte(" TJ")); n != 4 {
			t.Errorf("%s has %d text showing operators, want 4", variant, n)
		}
	}
	for _, variant := range []string{"pdf/a-2b", "pdf/x-4"} {
		logs := testutil.CaptureLogs(t)
		out := writePDF(t, source, pdf.Options{Variant: variant})
		if w := logs.Warnings(); len(w) != 0 {
			t.Errorf("%s warnings = %q, want none", variant, w)
		}
		if n := bytes.Count(out, []byte(" TJ")); n != 5 {
			t.Errorf("%s has %d text showing operators, want 5", variant, n)
		}
	}
}

// Shadows never add to the text a reader extracts, neither in untagged nor in
// tagged documents, whatever the script or the alignment.
func TestTextShadowDoesNotChangeExtractedText(t *testing.T) {
	path := testutil.PopplerPdftotext(t)
	testutil.AssertNoLogs(t)
	const page = `<html lang="en"><style>
		p { font-size: 20px }
		.shadow { %s }
		.rtl { direction: rtl }
	</style>
	<p class="shadow">Shadowed words</p>
	<p class="shadow rtl">كلمات مظللة</p>
	<p class="shadow" style="text-align: justify">one two three four five</p>
	<p class="shadow">fi ffl office</p>`
	extract := func(t *testing.T, source string, variant string) string {
		t.Helper()
		file := filepath.Join(t.TempDir(), "shadow.pdf")
		if err := os.WriteFile(file, writePDF(t, source, pdf.Options{Variant: variant}), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
		if err != nil {
			t.Fatalf("pdftotext: %v\n%s", err, out)
		}
		return string(out)
	}
	for _, variant := range []string{"", "pdf/ua-1"} {
		t.Run("variant "+variant, func(t *testing.T) {
			plain := extract(t, fmt.Sprintf(page, ""), variant)
			source := fmt.Sprintf(page, "text-shadow: 2px 2px red, -1px -1px rgba(0, 0, 255, 0.5)")
			if got := extract(t, source, variant); got != plain {
				t.Errorf("extracted text differs with shadows:\ngot  %q\nwant %q", got, plain)
			}
		})
	}
}

// Blurred shadows need transparency: where the standard forbids it, they are
// drawn sharp with one warning; later parts draw them through a soft mask.
func TestTextShadowBlurByStandard(t *testing.T) {
	const source = `<html lang="en"><p style="text-shadow: 1px 1px 3px red">a</p><p style="text-shadow: 1px 1px 3px red">b`
	for _, variant := range []string{"pdf/a-1b", "pdf/a-1a", "pdf/x-1a", "pdf/x-3"} {
		logs := testutil.CaptureLogs(t)
		out := writePDF(t, source, pdf.Options{Variant: variant, Uncompressed: true})
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "blur") {
			t.Errorf("%s warnings = %q, want one about the blur", variant, w)
		}
		assertLacks(t, out, "/SMask <<", "/Luminosity")
		if n := bytes.Count(out, []byte(" TJ")); n != 4 {
			t.Errorf("%s has %d text showing operators, want 2 sharp shadows and 2 texts", variant, n)
		}
	}
	for _, variant := range []string{"pdf/a-2b", "pdf/a-3b", "pdf/a-4u", "pdf/x-4", "pdf/ua-1"} {
		logs := testutil.CaptureLogs(t)
		out := writePDF(t, source, pdf.Options{Variant: variant, Uncompressed: true})
		if w := logs.Warnings(); len(w) != 0 {
			t.Errorf("%s warnings = %q, want none", variant, w)
		}
		assertContains(t, out, []byte("/Luminosity"))
	}
}
