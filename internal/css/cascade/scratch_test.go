package cascade

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/selector"
)

// use makes the scratch storage of c look as an element matching n rules
// left it.
func use(c *cascader, n int) {
	if cap(c.steps) < n {
		c.steps = make([]step, 0, n)
		c.matches = make([]selector.Match, 0, n)
		c.key = make([]byte, 0, n)
	}
	c.steps, c.matches, c.key = c.steps[:n], c.matches[:n], c.key[:n]
}

func TestCascaderKeepsScratchWhileElementsNeedIt(t *testing.T) {
	c := &cascader{}
	use(c, 2*maxScratch)
	steps := &c.steps[:1][0]
	for i := range 10 * scratchIdle {
		c.trim()
		if cap(c.steps) == 0 || &c.steps[:1][0] != steps {
			t.Fatalf("element %d: the scratch storage was dropped while elements need it", i)
		}
		// Elements needing a little less than the storage keep it too.
		n := 2 * maxScratch
		if i%2 == 1 {
			n = maxScratch + 1
		}
		use(c, n)
	}
}

func TestCascaderDropsScratchNoLongerNeeded(t *testing.T) {
	c := &cascader{}
	for round := range 3 {
		use(c, 2*maxScratch)
		dropped := -1
		for i := range 2 * scratchIdle {
			c.trim()
			if cap(c.steps) == 0 {
				if cap(c.matches) != 0 || cap(c.key) != 0 {
					t.Fatalf("round %d: only part of the scratch storage was dropped", round)
				}
				dropped = i
				break
			}
			use(c, 3)
		}
		if dropped != scratchIdle {
			t.Fatalf("round %d: the scratch storage was dropped after %d small elements, want %d", round, dropped, scratchIdle)
		}
		// Small storage is kept.
		use(c, 3)
		for range 2 * scratchIdle {
			c.trim()
		}
		if cap(c.steps) == 0 {
			t.Fatalf("round %d: small scratch storage was dropped", round)
		}
		c.steps, c.matches, c.key = nil, nil, nil
	}
}
