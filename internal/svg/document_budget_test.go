package svg

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

func quietTestStream() *stream.Stream {
	return stream.New(stream.NewResources(writer.Ref{Num: 1}), stream.Options{Logger: slog.New(slog.DiscardHandler)})
}

// Each drawing of an image stops at its own limit of nodes, but drawing the
// same image again starts over: a 1 kB document at its limit shown a few
// hundred times made gigabytes of content. The nodes are also charged to a
// budget shared by the document, and once it is exhausted the following
// images are left out.
func TestRepeatedImagesShareTheDocumentBudget(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	img, err := NewImage([]byte(head+`<defs><rect id="l0" width="1" height="1"/>`+useLevels(3)+
		`</defs><use href="#l3"/></svg>`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	s := quietTestStream()
	// Leave room for two drawings of the 1111 nodes of the image, about
	// 2250 with the weight of what they write, and part of a third, which
	// is taken back when the budget runs out.
	if !s.ChargeNodes(stream.MaxDrawnNodes - 5500) {
		t.Fatal("budget refused")
	}
	var sizes []int
	for range 5 {
		img.Draw(s, 100, 100, "")
		sizes = append(sizes, len(s.Bytes()))
	}
	if sizes[0] == 0 || sizes[1] <= sizes[0] {
		t.Fatalf("first drawings within the budget missing, content sizes %v", sizes)
	}
	if sizes[3] != sizes[2] || sizes[4] != sizes[2] {
		t.Fatalf("drawings after the budget ran out not left out, content sizes %v", sizes)
	}
	if s.NodesLeft() {
		t.Fatal("budget not exhausted")
	}
	if b := stateBalance(s.Bytes()); b != 0 {
		t.Errorf("q/Q balance after the budget ran out is %d, want 0", b)
	}
}

// What a drawing leaves in the document is charged by weight: the stops of
// a gradient are written as functions for each shape they paint, path
// segments and letters as operators. A budget that counted them as one node
// per few items let repeated images take tens of gigabytes.
func TestDocumentBudgetWeighsWhatIsWritten(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	var stops strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&stops, `<stop offset="%g" stop-color="#%06x"/>`, float64(i)/1000, i*4099)
	}
	path := "M0 0" + strings.Repeat(" l1 1", 8000)
	for name, tc := range map[string]struct {
		svg string
		min int // nodes the drawing must charge at least
	}{
		"gradient stops": {head + `<defs><linearGradient id="g">` + stops.String() +
			`</linearGradient></defs><rect width="10" height="10" fill="url(#g)"/></svg>`, 1000 * stopWeight / 64},
		"path segments": {head + `<path d="` + path + `" stroke="black"/></svg>`, 8000 * segmentWeight / 64},
		"letters":       {head + `<text y="10">` + strings.Repeat("a", 4000) + `</text></svg>`, 4000 * letterWeight / 64},
	} {
		t.Run(name, func(t *testing.T) {
			img, err := NewImage([]byte(tc.svg), "", Env{})
			if err != nil {
				t.Fatal(err)
			}
			s := quietTestStream()
			s.ChargeNodes(stream.MaxDrawnNodes - tc.min + 50)
			img.Draw(s, 100, 100, "")
			if s.NodesLeft() {
				t.Errorf("drawing charged less than %d nodes to the document", tc.min-50)
			}
			// The same drawing in a fresh document stays within budget.
			fresh := quietTestStream()
			fresh.ChargeNodes(stream.MaxDrawnNodes - 2*tc.min - 2000)
			img.Draw(fresh, 100, 100, "")
			if !fresh.NodesLeft() {
				t.Errorf("drawing charged more than twice its weight")
			}
		})
	}
}
