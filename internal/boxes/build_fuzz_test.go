package boxes_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/testutil/fuzzdoc"
)

// fuzzRootStyles are the styles given to the root element or the body,
// selected by the last byte of the input: the root can make any kind of
// box, or none.
var fuzzRootStyles = []string{
	"",
	"html{display:none}",
	"html{display:inline}",
	"html{display:table}",
	"html{display:inline-table}",
	"html{display:table-row}",
	"html{display:table-row-group}",
	"html{display:table-cell}",
	"html{display:table-column}",
	"html{display:table-column-group}",
	"html{display:table-caption}",
	"html{display:list-item}",
	"html{display:flex}",
	"html{display:grid}",
	"html{display:inline-block}",
	"html{float:footnote}",
	"html{position:running(r)}",
	"html{content:'x' counter(a)}",
	"body{display:none}",
	"body{display:table-cell}",
	"body{float:footnote}",
	"body{position:running(r)}",
	"html,body{display:table-column}",
}

// FuzzBuildTree builds the box tree of generated documents and checks the
// invariants that hold for any input: no panic, the box rules of the
// formatting model (boxtest.SanityChecks), no box shared between two
// places of the tree, and table cells with spans and grid positions in
// range.
func FuzzBuildTree(f *testing.F) {
	for _, s := range [][]byte{
		nil,
		[]byte("hello world, a plain seed"),
		bytes.Repeat([]byte{1}, 64),
		bytes.Repeat([]byte{3, 7, 255, 0, 12}, 40),
		[]byte("\x05\x02\x09\x03table\x01grid\x04flex\x08svg\x0bimg\x0c"),
		append(bytes.Repeat([]byte{9, 4, 200}, 30), 5),
		append(bytes.Repeat([]byte{17, 250, 3, 1}, 30), 19),
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		testutil.CaptureLogs(t)
		cfg := fuzzdoc.Config{Features: fuzzdoc.All}
		var root string
		if n := len(data); n > 0 {
			root = fuzzRootStyles[int(data[n-1])%len(fuzzRootStyles)]
			if data[n-1] >= 128 {
				// Spans past the largest value HTML keeps.
				cfg.MaxSpan = 1200
			}
		}
		src := fuzzdoc.Generate(data, cfg)
		src = strings.Replace(src, "<head>", "<head><style>"+root+"</style>", 1)
		doc := boxtest.NewDocument(t, src, boxtest.Options{})
		tree, err := doc.Builder.Build(doc.HTML)
		if err != nil {
			// Only a root element without box makes no tree.
			if !strings.Contains(err.Error(), "root element") {
				t.Fatalf("build: %v\n%s", err, src)
			}
			return
		}
		boxtest.SanityChecks(t, tree)
		// Layout makes the anonymous boxes of footnotes in the footnote
		// area, a block, where an inline footnote can hold blocks.
		for _, footnote := range doc.Builder.Footnotes {
			area := boxes.AnonymousFrom(boxes.KindBlock, footnote, []boxes.Box{footnote})
			boxtest.SanityChecks(t, boxes.CreateAnonymousBoxes(area))
		}
		if t.Failed() {
			t.Fatalf("improper box tree for\n%s", src)
		}
		checkTree(t, tree, src)
	})
}

// checkTree checks that no box is reached twice in the tree, columns
// included, and that table cells have spans and positions in range. The
// spans of cells in running elements are resolved when the elements are
// placed in page margins.
func checkTree(t *testing.T, root boxes.Box, src string) {
	t.Helper()
	seen := map[boxes.Box]bool{}
	visit := func(b boxes.Box) {
		if seen[b] {
			t.Fatalf("box %v is in the tree twice\n%s", b, src)
		}
		seen[b] = true
	}
	var walk func(b boxes.Box, running bool)
	walk = func(b boxes.Box, running bool) {
		visit(b)
		running = running || b.IsRunning()
		switch b := b.(type) {
		case *boxes.AbsolutePlaceholder:
			walk(b.Box, running)
			return
		case *boxes.TableCellBox:
			if !running && (b.ColSpan < 1 || b.ColSpan > boxes.MaxSpan || b.RowSpan < 1 || b.RowSpan > boxes.MaxRowSpan || b.GridX < 0) {
				t.Fatalf("cell with colspan %d, rowspan %d at %d\n%s", b.ColSpan, b.RowSpan, b.GridX, src)
			}
		case boxes.TableLike:
			for _, g := range b.TableBase().ColumnGroups {
				visit(g)
				for _, c := range g.Children {
					visit(c)
				}
			}
		}
		for _, c := range boxes.ChildrenOf(b) {
			walk(c, running)
		}
	}
	walk(root, false)
}
