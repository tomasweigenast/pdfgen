package boxes_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// generatedText returns the text of the text boxes of a tree.
func generatedText(root boxes.Box) string {
	var text strings.Builder
	for box := range boxes.Descendants(root, true) {
		if t, ok := box.(*boxes.TextBox); ok {
			text.WriteString(t.Text)
		}
	}
	return text.String()
}

// A counter in an additive counter style is up to 64 KiB of text: a few
// bytes of a document generated gigabytes to lay out. The generated text
// of a tree is cut past MaxGeneratedText bytes, on a character boundary.
func TestGeneratedTextIsBounded(t *testing.T) {
	symbol := strings.Repeat("é", 500)
	root := boxtest.ParseAll(t, `<style>
        @counter-style big { system: additive; additive-symbols: 2 '`+symbol+`', 1 '`+symbol+`' }
        p::before { content: counter(c, big) }
        p { counter-set: c 130 }
      </style>`+strings.Repeat("<p>a", 200))
	text := generatedText(root)
	if len(text) > boxes.MaxGeneratedText+200 {
		t.Errorf("%d bytes of text, want at most %d", len(text), boxes.MaxGeneratedText+200)
	}
	if len(text) < boxes.MaxGeneratedText/2 {
		t.Errorf("%d bytes of text, want the generated text up to the limit", len(text))
	}
	if !utf8.ValidString(text) {
		t.Error("generated text cut inside a character")
	}
	if !strings.HasSuffix(text, "a") {
		t.Error("text of the document cut with the generated text")
	}
}

// Short generated texts are not cut.
func TestShortGeneratedTextIsKept(t *testing.T) {
	root := boxtest.ParseAll(t, `<style>p::before { content: "x" attr(title) }</style>`+
		strings.Repeat(`<p title="yz">a`, 1000))
	if got, want := generatedText(root), strings.Repeat("xyza", 1000); got != want {
		t.Errorf("text of %d bytes, want %d", len(got), len(want))
	}
}
