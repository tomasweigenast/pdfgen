package anchors_test

import (
	"fmt"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// preorder returns the labels of nodes in depth-first order.
func preorder(nodes []anchors.Node, out *[]string) {
	for _, n := range nodes {
		*out = append(*out, n.Label)
		preorder(n.Children, out)
	}
}

// visible counts the items an outline shows: the open ones and their
// descendants (ISO 32000-1 §12.3.3).
func visible(nodes []anchors.Node) int {
	n := len(nodes)
	for _, c := range nodes {
		if c.State != "closed" {
			n += visible(c.Children)
		}
	}
	return n
}

// checkOutline walks the outline items of file from first, checking the
// links between siblings and parents, and returns the number of items under
// parent, with those that /Count says are open.
func checkOutline(t *testing.T, file *writer.PDF, parent writer.Ref, first writer.Object) (items int, labels []string) {
	t.Helper()
	var prev writer.Ref
	for ref, ok := first.(writer.Ref); ok; {
		o, found := file.Object(ref)
		if !found {
			t.Fatalf("outline item %v does not exist", ref)
		}
		d := o.(*writer.Dict)
		if got, _ := d.Get("Parent"); got != parent {
			t.Fatalf("item %v has the parent %v, want %v", ref, got, parent)
		}
		if got, _ := d.Get("Prev"); prev != (writer.Ref{}) && got != prev {
			t.Fatalf("item %v has the previous item %v, want %v", ref, got, prev)
		} else if prev == (writer.Ref{}) && got != nil {
			t.Fatalf("the first item %v has a previous item", ref)
		}
		title, _ := d.Get("Title")
		labels = append(labels, string(title.(writer.String).Bytes()))
		items++
		if kid, has := d.Get("First"); has {
			n, kidLabels := checkOutline(t, file, ref, kid)
			items += n
			labels = append(labels, kidLabels...)
			if last, _ := d.Get("Last"); last == nil {
				t.Fatalf("item %v has children and no /Last", ref)
			}
		}
		next, has := d.Get("Next")
		if !has {
			if last, _ := file.Object(parent); last != nil {
				if l, _ := last.(*writer.Dict).Get("Last"); l != ref {
					t.Fatalf("the last child of %v is %v, not %v", parent, l, ref)
				}
			}
			break
		}
		prev = ref
		ref, ok = next.(writer.Ref)
	}
	return items, labels
}

// FuzzOutline builds the outline of bookmarks whose levels jump, repeat and
// reach very large values, over several pages, and checks that the tree holds
// every bookmark in order, that the file's outline items link to each other
// consistently, and that the /Count of the root is the number of items shown.
func FuzzOutline(f *testing.F) {
	f.Add([]byte{1, 4, 3, 2, 1})
	f.Add([]byte{1, 1, 1, 1})
	f.Add([]byte{3, 2, 1, 2, 3, 1})
	f.Add([]byte{255, 1, 255, 2, 254, 0, 255})
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 400 {
			t.Skip()
		}
		b := anchors.NewTreeBuilder()
		var want []string
		var page []anchors.Bookmark
		pages := 0
		flush := func() {
			b.AddPage(page, pages, matrix.Identity)
			page = nil
			pages++
		}
		for i, c := range data {
			// The top bits pick a huge level, the low bits a small one; levels
			// are at least 1, as bookmark-level is.
			level := int(c&0x0f) + 1
			if c&0xf0 == 0xf0 {
				level = int(c)<<24 | i
			}
			label := fmt.Sprintf("b%d", i)
			state := ""
			if c&0x10 != 0 {
				state = "closed"
			}
			page = append(page, anchors.Bookmark{Level: level, Label: label, State: state})
			want = append(want, label)
			if c&0x30 == 0x30 {
				flush()
			}
		}
		flush()

		tree := b.Tree()
		var got []string
		preorder(tree, &got)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("the tree holds %v, want %v", got, want)
		}

		file := writer.New()
		refs := make([]writer.Ref, pages)
		for i := range refs {
			refs[i] = file.AddPage(writer.NewDict("Type", writer.Name("Page")))
		}
		anchors.AddOutlines(file, tree, refs)
		root, ok := file.Catalog().Get("Outlines")
		if len(want) == 0 {
			if ok {
				t.Fatal("an empty outline was written")
			}
			return
		}
		o, _ := file.Object(root.(writer.Ref))
		rootDict := o.(*writer.Dict)
		first, _ := rootDict.Get("First")
		items, labels := checkOutline(t, file, root.(writer.Ref), first)
		if items != len(want) || fmt.Sprint(labels) != fmt.Sprint(want) {
			t.Fatalf("the outline items are %v, want %v", labels, want)
		}
		if count, _ := rootDict.Get("Count"); count != writer.Int(visible(tree)) {
			t.Fatalf("/Count = %v, want %d", count, visible(tree))
		}
	})
}
