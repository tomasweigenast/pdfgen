package validation

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// nested returns depth rules nested in a rule whose prelude is prelude, each
// with the same prelude and a declaration.
func nested(prelude string, depth int) []syntax.Node {
	css := strings.Repeat(prelude+"{color:red;", depth) + strings.Repeat("}", depth)
	return syntax.ParseBlocksContents(css, false, false)
}

func TestNestedSelectorsBounded(t *testing.T) {
	for _, tc := range []struct {
		prelude string
		depth   int
		parent  string
	}{
		// Each level references its parent once per selector of the list.
		{"a,b,c,d", 10, "p"},
		{"& &,& &", 10, "p"},
		// A long chain makes each level compile all of its ancestors.
		{"b", 6000, "p"},
		// A parent reference costs as much as everything inside its :is().
		{strings.Repeat("& ", 1000), 1, ":is(" + strings.Repeat("a b c,", 4000) + "x)"},
	} {
		start := time.Now()
		capture := logging.StartCapture()
		out, err := PreprocessRuleDeclarations(nil, "", nested(tc.prelude, tc.depth), syntax.ParseComponentValueList(tc.parent, false))
		capture.Close()
		if err != nil {
			t.Fatalf("%q×%d: %v", tc.prelude, tc.depth, err)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%q×%d: took %v", tc.prelude, tc.depth, d)
		}
		if len(out) >= tc.depth {
			t.Errorf("%q×%d: %d declarations kept, want the deepest rules ignored", tc.prelude, tc.depth, len(out))
		}
		if !strings.Contains(strings.Join(capture.Lines(), "\n"), "selector too complex") {
			t.Errorf("%q×%d: no warning", tc.prelude, tc.depth)
		}
	}

	// Plausible nesting is kept.
	out, err := PreprocessRuleDeclarations(nil, "", nested("a,b,c", 4), syntax.ParseComponentValueList("p", false))
	if err != nil || len(out) != 4 {
		t.Errorf("got %d declarations, err %v, want 4", len(out), err)
	}
}
