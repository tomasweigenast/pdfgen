package layout

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"

	_ "github.com/tomasweigenast/pdfgen/seadict"
)

func TestThaiParagraphWrapsBetweenWords(t *testing.T) {
	// Thai has no glyphs in the test font, so the widths depend on the
	// fallback font: the test checks where the lines end, not how many fit.
	d := renderPage(t, `
      <style>
        p { font-family: testfont; font-size: 16px; width: 100px; line-height: 1 }
      </style>
      <p lang="th">ฉันกินข้าวที่บ้านเพื่อนวันนี้ ฉันกินข้าวที่บ้านเพื่อนวันนี้</p>
    `)
	paragraph := kids(t, d.body(t), 1)[0]
	lines := boxes.ChildrenOf(paragraph)
	if len(lines) < 3 {
		t.Fatalf("%d lines, want the text wrapped in several", len(lines))
	}
	wordEnds := map[int]bool{}
	// The space between the sentences is removed where a line breaks.
	offset := 0
	for _, w := range []string{"ฉัน", "กิน", "ข้าว", "ที่", "บ้าน", "เพื่อน", "วัน", "นี้", "ฉัน", "กิน", "ข้าว", "ที่", "บ้าน", "เพื่อน", "วัน", "นี้"} {
		offset += len([]rune(w))
		wordEnds[offset] = true
	}
	offset = 0
	for i, line := range lines {
		offset += len([]rune(strings.ReplaceAll(allText(line), " ", "")))
		if i < len(lines)-1 && !wordEnds[offset] {
			t.Errorf("line %d ends at character %d, inside a word", i, offset)
		}
	}
}
