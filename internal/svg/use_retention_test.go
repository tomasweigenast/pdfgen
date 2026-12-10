package svg

import (
	"runtime"
	"testing"
	"weak"
)

// A use element draws a fresh copy of the element it references, and does
// not keep it once drawn: every inline svg element of an HTML document is
// kept until the end of the rendering, and a few hundred of them, each
// expanding to its limit of nodes, kept gigabytes of copies.
func TestUseDoesNotKeepItsCopyOnceDrawn(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">` +
		`<defs><g id="g"><rect id="r" width="1" height="1"/></g></defs><use href="#g"/><use href="#g" x="2"/></svg>`
	img, err := NewImage([]byte(svg), "", Env{Logger: quietLogger})
	if err != nil {
		t.Fatal(err)
	}
	var copies []weak.Pointer[Node]
	img.svg.beforeDrawNode = func(node *Node) {
		if node.Attrib["id"] == "r" {
			copies = append(copies, weak.Make(node))
		}
	}
	img.Draw(newTestStream(), 10, 10, "")
	if len(copies) != 2 {
		t.Fatalf("%d copies drawn, want 2", len(copies))
	}
	for range 3 {
		runtime.GC()
	}
	for i, c := range copies {
		if c.Value() != nil {
			t.Errorf("copy %d is kept by the document", i)
		}
	}
	runtime.KeepAlive(img)

	// The document draws the same way again.
	first, second := newTestStream(), newTestStream()
	img.Draw(first, 10, 10, "")
	img.Draw(second, 10, 10, "")
	if string(first.Bytes()) != string(second.Bytes()) || len(first.Bytes()) == 0 {
		t.Errorf("second drawing differs:\n%s\n---\n%s", first.Bytes(), second.Bytes())
	}
}
