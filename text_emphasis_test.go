package pdfgen_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// In a tagged PDF the emphasis marks are artifacts, outside of the marked
// content of the text; in every PDF their text is empty, so extracting the
// text of the page does not give the marks.
func TestTextEmphasisMarksAreArtifacts(t *testing.T) {
	const page = `<!DOCTYPE html><html lang="en"><head><title>Emphasis</title>
		<style>body { font: 10px testfont } p { text-emphasis: "*" red }</style></head>
		<body><p>ab cd</p></body></html>`
	artifact := regexp.MustCompile(`(?s)/Artifact\s+BMC\s+/Span\s*<</ActualText \(\)>>\s*BDC.*?EMC\s*EMC`)
	tests := []struct {
		name string
		opts pdfgen.Options
		tags bool
	}{
		{"untagged", pdfgen.Options{}, false},
		{"tagged", pdfgen.Options{PDFTags: true}, true},
		{"pdf/ua-1", pdfgen.Options{PDFVariant: "pdf/ua-1"}, true},
		{"pdf/a-2b", pdfgen.Options{PDFVariant: "pdf/a-2b"}, false},
		{"pdf/a-1b", pdfgen.Options{PDFVariant: "pdf/a-1b"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdf := string(writeFakePDF(t, fakeHTML(t, page), tt.opts))
			if got := strings.Count(pdf, "ActualText"); got != 1 {
				t.Errorf("%d empty ActualText sequences, want 1 (one line of text)", got)
			}
			want := 0
			if tt.tags {
				want = 1
			}
			if got := len(artifact.FindAllString(pdf, -1)); got != want {
				t.Errorf("%d marks drawn as artifacts, want %d", got, want)
			}
		})
	}
}
