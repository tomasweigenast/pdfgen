package computed

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestChunkMaskFitsEveryChunk(t *testing.T) {
	if numChunks > 64 {
		t.Fatalf("numChunks = %d, the shared mask holds 64", numChunks)
	}
}

func TestCopyIsIndependentOfTheOriginal(t *testing.T) {
	orig := New(nil)
	orig.Set(props.PropMarginTop, props.Px(5))
	orig.setCustom("--a", props.Tokens{})
	orig.setSpecified(props.PropFloat, props.Keyword("left"))

	cp := orig.Copy()
	cp.Set(props.PropMarginTop, props.Px(9))
	cp.Set(props.PropMarginBottom, props.Px(7))
	cp.setCustom("--b", props.Tokens{})
	cp.deleteCustom("--a")
	cp.setSpecified(props.PropFloat, props.Keyword("right"))
	cp.unstore(props.PropMarginTop)

	if got := orig.Get(props.PropMarginTop); got != props.Px(5) {
		t.Errorf("original margin-top = %v, want 5px", got)
	}
	if _, ok := orig.lookup(props.PropMarginBottom); ok {
		t.Error("original gained the copy's margin-bottom")
	}
	if _, ok := orig.custom["--a"]; !ok || len(orig.custom) != 1 {
		t.Errorf("original custom = %v", orig.custom)
	}
	if got := orig.specified[props.PropFloat]; got != props.Keyword("left") {
		t.Errorf("original specified float = %v", got)
	}

	// And the other way round.
	cp2 := orig.Copy()
	orig.Set(props.PropMarginTop, props.Px(1))
	orig.setCustom("--c", props.Tokens{})
	orig.setSpecified(props.PropFloat, props.Keyword("none"))
	if got := cp2.Get(props.PropMarginTop); got != props.Px(5) {
		t.Errorf("copy margin-top = %v, want 5px", got)
	}
	if _, ok := cp2.custom["--c"]; ok {
		t.Error("copy gained the original's custom property")
	}
	if got := cp2.specified[props.PropFloat]; got != props.Keyword("left") {
		t.Errorf("copy specified float = %v", got)
	}
}

func TestCopyWhileComputingKeepsChunksPrivate(t *testing.T) {
	orig := New(nil)
	id := props.PropWidth
	c := orig.chunk(id)
	c.computing |= 1 << (id % chunkSize)
	cp := orig.Copy()
	if cp.chunks[id/chunkSize] == orig.chunks[id/chunkSize] {
		t.Fatal("a chunk being computed is shared")
	}
	if orig.shared&(1<<(id/chunkSize)) != 0 {
		t.Error("a chunk being computed is marked shared")
	}
	c.computing = 0

	// Lazy computation on both styles stays apart.
	a := New(nil)
	a.Set(props.PropMarginTop, props.Px(3))
	b := a.Copy()
	_ = b.Width()
	_ = a.Height()
	if got := a.MarginTop(); got != props.Px(3) {
		t.Errorf("margin-top = %v", got)
	}
}
