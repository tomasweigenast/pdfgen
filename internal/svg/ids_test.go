package svg

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// Looking up many ids of elements nested deep in a document takes memory in
// proportion to the document, not to the number of ids times their depth.
func TestLookingUpDeepIDsTakesLinearMemory(t *testing.T) {
	const depth, ids = 10000, 3000
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><defs>`)
	b.WriteString(strings.Repeat(`<g>`, depth))
	for i := range ids {
		fmt.Fprintf(&b, `<rect id="r%d"/>`, i)
	}
	b.WriteString(strings.Repeat(`</g>`, depth))
	b.WriteString(`</defs>`)
	for i := range ids {
		fmt.Fprintf(&b, `<use href="#r%d"/>`, i)
	}
	b.WriteString(`</svg>`)
	doc, err := Parse([]byte(b.String()), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range ids {
		if doc.tree.Child(fmt.Sprintf("r%d", i)) == nil {
			t.Fatalf("r%d not found", i)
		}
	}
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64<<20 {
		t.Errorf("looking up %d ids allocated %d MB, input is %d kB", ids, allocated>>20, b.Len()>>10)
	}
}
