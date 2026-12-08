package computed

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// Each custom property that repeats a large one keeps its own copy of the
// substituted tokens, so the memory kept for a stylesheet is the product of
// the number of properties and the size of the value, not their sum.
func TestVarCopiesAreBoundedPerContext(t *testing.T) {
	const props, tokens = 2000, 15000
	var css strings.Builder
	css.WriteString("--a0:" + strings.Repeat(" 1", tokens) + ";")
	for i := 0; i < props; i++ {
		fmt.Fprintf(&css, "--b%d: var(--a0);", i)
	}
	var decl strings.Builder
	for i := 0; i < props; i++ {
		fmt.Fprintf(&decl, "--c%d: var(--b%d);", i, i)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	root := family(t, css.String())[0]
	for i := 0; i < props; i++ {
		root.Custom(fmt.Sprintf("--b%d", i))
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(root)
	kept := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("kept %d MB for %d tokens of input", kept>>20, tokens)
	if kept > 128<<20 {
		t.Errorf("the custom properties of one element keep %d MB", kept>>20)
	}
}
