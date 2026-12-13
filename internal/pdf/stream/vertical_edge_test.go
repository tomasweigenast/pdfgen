package stream_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// A line with nothing to draw, from no text to only default-ignorable
// characters, shows no glyphs and does not fail.
func TestShowVerticalLineEmptyDrawsNothing(t *testing.T) {
	for _, c := range []struct{ text, orientation string }{
		{"", "mixed"},
		{"", "upright"},
		{" ", "mixed"},
		{"\u200b", "mixed"},
		{"\u200b", "upright"},
		{"\ufeff\u200b", "upright"},
	} {
		line, text := verticalLine(t, "vertical/verttt.ttf", c.text, c.orientation)
		img := testutil.RasterizePDF(t, renderVerticalLine(t, line, text), testutil.PixelZoom)
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				if inked(img, x, y) {
					t.Fatalf("%q (%s): pixel (%d, %d) inked", c.text, c.orientation, x, y)
				}
			}
		}
	}
}

// Rotated glyphs selected by vrt2 are shown upright, and still extract as
// their text.
func TestShowVerticalLineRotatedText(t *testing.T) {
	path, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not found in PATH")
	}
	for _, c := range []struct{ font, text, orientation string }{
		{"vertical/vertcff.otf", "AB", "mixed"},
		{"vertical/vertcff.otf", "A B", "mixed"},
		{"vertical/verttt.ttf", "AA", "upright"},
	} {
		line, text := verticalLine(t, c.font, c.text, c.orientation)
		file := filepath.Join(t.TempDir(), "vertical.pdf")
		if err := os.WriteFile(file, renderVerticalLine(t, line, text), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
		if err != nil {
			t.Fatalf("%s %q: pdftotext: %v\n%s", c.font, c.text, err, out)
		}
		want := strings.Join(strings.Fields(c.text), "")
		if got := strings.Join(strings.Fields(string(out)), ""); got != want {
			t.Errorf("%s %q: extracted text = %q, want %q", c.font, c.text, got, want)
		}
	}
}
