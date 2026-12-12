package svg

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// Letters laid out again from a kept shape are charged to the budget of the
// document again: the budget bounds what the drawing writes, and every
// occurrence of a letter writes its operators.
func TestCachedLetterShapesAreChargedToTheBudget(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	letters := strings.Repeat("a", 2000)
	for name, tc := range map[string]struct {
		svg  string
		fits bool
	}{
		"one text": {head + `<text y="10">` + letters + `</text></svg>`, true},
		"two texts, the second one from the cache": {
			head + `<text y="10">` + letters + `</text><text y="20">` + letters + `</text></svg>`,
			false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			img, err := NewImage([]byte(tc.svg), "", Env{Logger: quietLogger})
			if err != nil {
				t.Fatal(err)
			}
			s := quietTestStream()
			// Room for one text of 2000 letters, about 1500 nodes of letters
			// and the nodes around them, but not for two.
			if !s.ChargeNodes(stream.MaxDrawnNodes - 2200) {
				t.Fatal("budget refused")
			}
			img.Draw(s, 100, 100, "")
			if left := s.NodesLeft(); left != tc.fits {
				t.Errorf("budget left after drawing: %v, want %v", left, tc.fits)
			}
		})
	}
}

// The shapes of the letters of one text are given to the next text of the
// same drawing, in the same style: the cache is the drawing's, not the
// node's.
func TestLetterShapesAreSharedWithinTheDrawing(t *testing.T) {
	img, err := NewImage([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`+
		`<text y="10">aaa</text><text y="20">aaa</text></svg>`), "", Env{Logger: quietLogger})
	if err != nil {
		t.Fatal(err)
	}
	var kept []int
	img.svg.beforeDrawNode = func(node *Node) {
		if node.Tag() == "text" {
			kept = append(kept, len(img.svg.letters))
		}
	}
	img.Draw(newTestStream(), 100, 100, "")
	if len(kept) != 2 || kept[0] != 0 || kept[1] == 0 {
		t.Errorf("letter shapes before each text: %v, want [0 1]", kept)
	}
}
