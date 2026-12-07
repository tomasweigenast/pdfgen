package pdf_test

import (
	"bytes"
	"regexp"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// variable.ttf and variable.otf are variable fonts with TrueType and CFF2
// outlines; variable-700.ttf and variable-700.otf are their static instances
// at wght 700, written by another tool.
func variableFontPage(file, settings string) string {
	return `<meta charset="utf-8"><style>
		@page { size: 300px 60px; margin: 0 }
		@font-face { font-family: test; src: url(` + file + `) }
		body { font-family: test; font-size: 40px; line-height: 60px; font-variation-settings: ` + settings + ` }
	</style>abcde`
}

func TestVariableFontIsDrawnAtItsInstance(t *testing.T) {
	testutil.AssertNoLogs(t)
	base := boxtest.WithBaseURL(cidFontsDir(t))
	render := func(file, settings string, opts pdf.Options) []byte {
		t.Helper()
		return testutil.WritePNG(t, writePDF(t, variableFontPage(file, settings), opts, base), testutil.PixelZoom)
	}
	for _, ext := range []string{"ttf", "otf"} {
		t.Run(ext, func(t *testing.T) {
			want := render("variable-700."+ext, "normal", pdf.Options{})
			def := render("variable."+ext, "normal", pdf.Options{})
			if bytes.Equal(def, want) {
				t.Fatal("the default instance draws like wght 700")
			}
			for name, opts := range map[string]pdf.Options{
				"subset":    {},
				"hinting":   {Hinting: true},
				"full font": {FullFonts: true},
			} {
				if !bytes.Equal(render("variable."+ext, "'wght' 700", opts), want) {
					t.Errorf("%s: wght 700 draws other glyphs than its static instance", name)
				}
			}
		})
	}
}

func TestVariableFontWidthsAreThoseOfItsInstance(t *testing.T) {
	testutil.AssertNoLogs(t)
	base := boxtest.WithBaseURL(cidFontsDir(t))
	widths := regexp.MustCompile(`/W \[1 \[([0-9. ]+)\]\]`)
	for _, ext := range []string{"ttf", "otf"} {
		out := writePDF(t, variableFontPage("variable."+ext, "'wght' 700"), pdf.Options{}, base)
		m := widths.FindSubmatch(out)
		// a b c d e at wght 700: the advances of the instance (500 600 1100 300
		// 600 at the default).
		if want := "680 600 1280 300 780"; m == nil || string(m[1]) != want {
			t.Errorf("%s: widths %q, want %q", ext, m, want)
		}
		if bytes.Contains(out, []byte("CFF2")) || bytes.Contains(out, []byte("gvar")) {
			t.Errorf("%s: the embedded font keeps variation data", ext)
		}
		if ext == "otf" && !bytes.Contains(out, []byte("/Subtype /OpenType")) {
			t.Errorf("%s: the font is not embedded as OpenType", ext)
		}
	}
}
