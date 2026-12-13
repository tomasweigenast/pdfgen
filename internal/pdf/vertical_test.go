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

// verticalSource is a vertical-rl document of two pages in the vertical test
// font, whose lines hold four characters.
const verticalSource = `<html lang="ja"><style>
	@font-face { font-family: vert; src: url(vertical/verttt.ttf) }
	@page { size: 60px 40px; margin: 0 }
	html { writing-mode: vertical-rl }
	body { margin: 0; font: 10px/1 vert }
	p { margin: 0 }
	.u { text-decoration: underline; text-emphasis: dot }
</style>
<p>あ漢あ漢あ漢</p><p class="u">漢あ、漢</p><p>ああ漢漢あ</p><p>漢漢漢あ。</p>
<table><tr><td>AB</td></tr></table>`

// extractPages returns the text of each page of a PDF file with pdftotext,
// skipping the test without it.
func extractPages(t *testing.T, out []byte, pages int) []string {
	t.Helper()
	path, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not found in PATH")
	}
	file := filepath.Join(t.TempDir(), "vertical.pdf")
	if err := os.WriteFile(file, out, 0o600); err != nil {
		t.Fatal(err)
	}
	text, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
	if err != nil {
		t.Fatalf("pdftotext: %v\n%s", err, text)
	}
	got := strings.Split(strings.TrimRight(string(text), "\f\n"), "\f")
	if len(got) != pages {
		t.Fatalf("got %d pages of text, want %d:\n%s", len(got), pages, text)
	}
	return got
}

// The vertical lines are extracted in reading order: down the lines, and
// from the right line to the left one, page after page.
func TestVerticalTextIsExtractedInReadingOrder(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	for _, variant := range []string{"", "pdf/ua-1"} {
		t.Run("variant "+variant, func(t *testing.T) {
			pages := extractPages(t, writePDF(t, verticalSource, pdf.Options{Variant: variant}), 2)
			want := [][]string{
				{"あ漢あ漢", "あ漢", "漢あ、漢", "ああ漢漢", "あ", "漢漢漢"},
				// A full stop does not start a line.
				{"あ。", "AB"},
			}
			for i, page := range pages {
				got := strings.Fields(page)
				if strings.Join(got, " ") != strings.Join(want[i], " ") {
					t.Errorf("page %d: extracted %q, want %q", i+1, got, want[i])
				}
			}
		})
	}
	for _, line := range logs.Lines() {
		if strings.HasPrefix(line, "ERROR") {
			t.Errorf("logged %q", line)
		}
	}
}

// The text of a tagged vertical document is in structure elements, and the
// table laid out apart is a figure whose content is not tagged again.
func TestVerticalTextIsTagged(t *testing.T) {
	out := writePDF(t, verticalSource, pdf.Options{Variant: "pdf/ua-1"})
	if n := bytes.Count(out, []byte("/S /P")); n < 4 {
		t.Errorf("got %d paragraphs in the structure tree, want 4 or more", n)
	}
	for _, mark := range []string{"/Span\n<</MCID", "/Figure\n<</MCID"} {
		if !bytes.Contains(out, []byte(mark)) {
			t.Errorf("no %q in the content", mark)
		}
	}
	// The table is a figure described by its text, without table elements.
	if !bytes.Contains(out, []byte("/S /Figure")) || !bytes.Contains(out, []byte("/Alt (AB)")) {
		t.Error("no figure described as \"AB\" in the structure tree")
	}
	for _, tag := range []string{"/S /Table", "/S /TD", "/S /TR"} {
		if bytes.Contains(out, []byte(tag)) {
			t.Errorf("%q in the structure tree", tag)
		}
	}
	// The emphasis marks and the underline are artifacts.
	if !bytes.Contains(out, []byte("/Artifact\nBMC")) {
		t.Error("no artifact in the content")
	}
}
