package layout_test

import (
	"fmt"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// wantNote checks the marker, the text and the callback of the first line
// of a note.
func wantNote(t testing.TB, note boxes.Box, marker, text string) {
	t.Helper()
	list := children(t, boxes.ChildrenOf(note)[0], 3)
	wantString(t, "note marker", firstText(t, list[0]), marker)
	wantString(t, "note text", textBox(t, list[1]), text)
	wantString(t, "note callback", firstText(t, list[2]), "b")
}

func TestOneNote(t *testing.T) {
	page := onlyPage(t, renderPages(t, `
		<style>
			@page {
				size: 10px 4px;
				@note-area { content: element(sidenotes, all-once) }
			}
			div { font: 2px/1 testfont }
			span { position: note(sidenotes); display: block }
		</style>
		<div>abc<span>de</span></div>`))
	list := children(t, page, 2)
	html, area := list[0], list[1]
	div := child(t, boxes.ChildrenOf(html)[0])
	line := children(t, boxes.ChildrenOf(div)[0], 2)
	wantString(t, "div text", textBox(t, line[0]), "abc")
	wantString(t, "note call", firstText(t, line[1]), "1")
	wantFloat(t, "div text y", line[0].Base().PositionY, 2)
	wantNote(t, boxes.ChildrenOf(area)[0], "1.", "de")
}

func TestSeveralBlockNotes(t *testing.T) {
	page := onlyPage(t, renderPages(t, `
		<style>
			@page {
				size: 30px 8px;
				@note-area { content: element(sidenotes, all-once) }
			}
			div { font: 2px/1 testfont }
			span { position: note(sidenotes); display: block }
		</style>
		<div>abc<span>de</span>
		  fgh<span>ij</span>
		  klm<span>no</span></div>`))
	list := children(t, page, 2)
	html, area := list[0], list[1]
	div := child(t, boxes.ChildrenOf(html)[0])
	line := boxes.ChildrenOf(boxes.ChildrenOf(div)[0])
	if len(line) < 6 {
		t.Fatalf("line has %d children, want at least 6", len(line))
	}
	for i, want := range []string{"abc", " fgh", " klm"} {
		wantString(t, fmt.Sprintf("text %d", i+1), textBox(t, line[2*i]), want)
		wantString(t, fmt.Sprintf("call %d", i+1), firstText(t, line[2*i+1]), fmt.Sprint(i+1))
	}
	wantFloat(t, "text 1 y", line[0].Base().PositionY, 6)
	wantFloat(t, "text 2 y", line[2].Base().PositionY, 6)
	wantFloat(t, "text 3 y", line[4].Base().PositionY, 6)

	notes := boxes.ChildrenOf(area)
	if len(notes) < 3 {
		t.Fatalf("note area has %d children, want at least 3", len(notes))
	}
	for i, want := range []string{"de", "ij", "no"} {
		wantNote(t, notes[i], fmt.Sprintf("%d.", i+1), want)
	}
}
