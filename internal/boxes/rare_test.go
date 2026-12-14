package boxes

import "testing"

func TestCopiesHaveTheirOwnRareFields(t *testing.T) {
	box := NewBlockBox("div", nil, nil, nil)
	box.SetBookmarkLabel("a")
	box.SetStringSet([]StringSetItem{{Name: "n", Text: "a"}})
	fragment := box.Copy().Base()
	fragment.SetBookmarkLabel("b")
	fragment.SetStringSet(nil)
	if box.BookmarkLabel() != "a" || len(box.StringSet()) != 1 {
		t.Fatalf("changing a copy changed the original: %q, %v", box.BookmarkLabel(), box.StringSet())
	}
	if fragment.BookmarkLabel() != "b" || fragment.StringSet() != nil {
		t.Fatalf("copy = %q, %v", fragment.BookmarkLabel(), fragment.StringSet())
	}
	deep := box.DeepCopy().Base()
	deep.SetBookmarkLabel("")
	if box.BookmarkLabel() != "a" {
		t.Fatal("changing a deep copy changed the original")
	}
}

func TestZeroRareFieldsAllocateNothing(t *testing.T) {
	box := NewTextBox("p", nil, nil, "a")
	box.SetFirstLetterStyle(nil)
	box.SetFirstLineStyle(nil)
	box.SetBorderImage(nil)
	box.SetMaskBorderImage(nil)
	box.SetTransformationMatrix(nil)
	box.SetViewportOverflow("")
	box.SetBookmarkLabel("")
	box.SetStringSet(nil)
	box.SetFootnote(nil)
	box.SetNote(nil)
	box.SetNoteCall(nil)
	box.SetNoteCallback(nil)
	box.SetMissingLink(nil)
	if box.rare != nil {
		t.Fatal("zero values allocated the rare fields")
	}
	if box.Copy().Base().rare != nil {
		t.Fatal("a copy allocated the rare fields")
	}
}

func TestCopyingABoxWithoutRareFieldsAllocatesOnlyTheBox(t *testing.T) {
	box := NewTextBox("p", nil, nil, "a")
	if allocs := testing.AllocsPerRun(100, func() { _ = box.Copy() }); allocs != 1 {
		t.Fatalf("copying a box allocates %g times, want 1", allocs)
	}
	box.SetBookmarkLabel("a")
	if allocs := testing.AllocsPerRun(100, func() { _ = box.Copy() }); allocs != 2 {
		t.Fatalf("copying a box with rare fields allocates %g times, want 2", allocs)
	}
}

func BenchmarkCopyTextBox(b *testing.B) {
	box := NewTextBox("p", nil, nil, "a")
	b.ReportAllocs()
	for b.Loop() {
		_ = box.CopyWithText("b")
	}
}
