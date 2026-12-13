package pdf_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

const effectsSource = `<html lang="en"><style>
	p { font-size: 20px }
	.masked { mask-image: linear-gradient(to right, black, transparent) }
	.luminance { mask: linear-gradient(white, black) luminance }
	.faded { filter: opacity(0.5) }
</style>
<p class="masked">Masked words</p>
<p class="luminance">Luminance words</p>
<p class="faded">Faded words</p>
<p>Plain words</p>`

// The text of masked and filtered elements stays real text, drawn in the
// group that the mask or the filter applies to.
func TestMaskedTextIsExtracted(t *testing.T) {
	path, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not found in PATH")
	}
	testutil.AssertNoLogs(t)
	for _, variant := range []string{"", "pdf/ua-1"} {
		t.Run("variant "+variant, func(t *testing.T) {
			out := writePDF(t, effectsSource, pdf.Options{Variant: variant})
			file := filepath.Join(t.TempDir(), "effects.pdf")
			if err := os.WriteFile(file, out, 0o600); err != nil {
				t.Fatal(err)
			}
			text, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
			if err != nil {
				t.Fatalf("pdftotext: %v\n%s", err, text)
			}
			got := strings.Join(strings.Fields(string(text)), " ")
			if want := "Masked words Luminance words Faded words Plain words"; got != want {
				t.Errorf("extracted text = %q, want %q", got, want)
			}
		})
	}
}

func TestMaskIsASoftMask(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, effectsSource, pdf.Options{})
	for _, want := range []string{"/SMask", "/S /Alpha", "/S /Luminosity", "/ca 0.5", "/CA 0.5"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
	plain := writePDF(t, `<p>Plain words`, pdf.Options{})
	assertLacks(t, plain, "/SMask", "/Group")
}

// Tagged text drawn in the group of a mask, a filter or an opacity keeps
// its marked content there: its structure element refers to it with a
// marked-content reference to the form, which has a key in the parent tree.
func TestTextInGroupsIsTagged(t *testing.T) {
	testutil.AssertNoLogs(t)
	for _, style := range []string{"mask-image: linear-gradient(black, black)", "filter: opacity(0.5)", "opacity: 0.5"} {
		out := writePDF(t, `<html lang="en"><p style="`+style+`">abc`, pdf.Options{Variant: "pdf/ua-1"})
		for _, want := range []string{"/Type /MCR", "/Stm ", "/MCID 0"} {
			if !bytes.Contains(out, []byte(want)) {
				t.Errorf("%s: PDF has no %q", style, want)
			}
		}
		// The page and the form both have a key in the parent tree.
		if n := bytes.Count(out, []byte("/StructParents ")); n != 2 {
			t.Errorf("%s: %d StructParents, want 2", style, n)
		}
	}
	plain := writePDF(t, `<html lang="en"><p>abc`, pdf.Options{Variant: "pdf/ua-1"})
	assertLacks(t, plain, "/Type /MCR")
}

// PDF/A-1, PDF/X-1a and PDF/X-3 forbid transparency: filters and masks are
// left out with a single warning, and the elements are drawn as without
// them. Later parts keep them.
func TestEffectsTransparencyByStandard(t *testing.T) {
	for _, variant := range []string{"pdf/a-1b", "pdf/a-1a", "pdf/x-1a", "pdf/x-3"} {
		logs := testutil.CaptureLogs(t)
		out := writePDF(t, effectsSource, pdf.Options{Variant: variant})
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "transparency") {
			t.Errorf("%s warnings = %q, want one about transparency", variant, w)
		}
		assertLacks(t, out, "/SMask", "/ca 0.5")
	}
	for _, variant := range []string{"pdf/a-2b", "pdf/a-3b", "pdf/a-4u", "pdf/ua-1", "pdf/x-4"} {
		testutil.AssertNoLogs(t)
		out := writePDF(t, effectsSource, pdf.Options{Variant: variant})
		for _, want := range []string{"/SMask", "/ca 0.5"} {
			if !bytes.Contains(out, []byte(want)) {
				t.Errorf("%s has no %q", variant, want)
			}
		}
	}
}

// The filter functions drawn with blend modes, blurs and shadows need
// transparency too: they are left out where the standard forbids it, and
// drawn with standard blend modes elsewhere.
func TestFilterFunctionsByStandard(t *testing.T) {
	const source = `<html lang="en"><style>p { font-size: 20px }</style>
<p style="filter: grayscale(1) blur(1px) contrast(2)">Filtered words</p>
<p style="filter: drop-shadow(1px 1px 2px red)">Shadowed words</p>`
	for _, variant := range []string{"pdf/a-1b", "pdf/x-1a", "pdf/x-3"} {
		logs := testutil.CaptureLogs(t)
		out := writePDF(t, source, pdf.Options{Variant: variant, Uncompressed: true})
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "transparency") {
			t.Errorf("%s warnings = %q, want one about transparency", variant, w)
		}
		assertLacks(t, out, "/SMask <<", "/BM")
	}
	for _, variant := range []string{"pdf/a-2b", "pdf/a-4u", "pdf/x-4"} {
		testutil.AssertNoLogs(t)
		out := writePDF(t, source, pdf.Options{Variant: variant, Uncompressed: true})
		for _, want := range []string{"/BM /Saturation", "/BM /ColorDodge", "/BM /ColorBurn", "/Luminosity", "/Alpha"} {
			if !bytes.Contains(out, []byte(want)) {
				t.Errorf("%s has no %q", variant, want)
			}
		}
	}
}
