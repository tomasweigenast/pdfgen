package computed

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// exponentialVars declares levels custom properties where each repeats the
// previous one ten times.
func exponentialVars(levels int) string {
	var b strings.Builder
	b.WriteString("--v0: 1 1 1 1 1 1 1 1 1 1;")
	for i := 1; i <= levels; i++ {
		fmt.Fprintf(&b, "--v%d:%s;", i, strings.Repeat(fmt.Sprintf(" var(--v%d)", i-1), 10))
	}
	return b.String()
}

func TestNestedVarExpansionIsBounded(t *testing.T) {
	s := family(t, exponentialVars(6))[0]
	if got := len(s.Custom("--v6")); got > maxVarTokens {
		t.Errorf("--v6 expands to %d tokens", got)
	}
	if got := len(s.Custom("--v2")); got == 0 {
		t.Error("a value under the limit became invalid")
	}
}

func TestRepeatedVarInOneValueIsBounded(t *testing.T) {
	s := family(t, "--v0: 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1; --big:"+strings.Repeat(" var(--v0)", 20000)+"; width: var(--big)")[0]
	if got := len(s.Custom("--big")); got > maxVarTokens {
		t.Errorf("--big expands to %d tokens", got)
	}
}

func TestVarExpansionOfAPropertyIsBounded(t *testing.T) {
	s := family(t, exponentialVars(6)+"margin-top: var(--v6)")[0]
	if got := s.MarginTop(); got != props.Px(0) {
		t.Errorf("margin-top = %#v, want the initial value", got)
	}
}

func TestDeeplyNestedVarIsResolvedInLinearTime(t *testing.T) {
	for _, depth := range []int{30, 70, 200} {
		css := "--x: 1px; width: " + strings.Repeat("calc(", depth) + "var(--x)" + strings.Repeat(")", depth)
		done := make(chan struct{})
		go func() {
			defer close(done)
			family(t, css)[0].Width()
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("depth %d: still resolving after 10s", depth)
		}
	}
}

// wrappedVars is exponentialVars with every level inside a block, so that
// the top-level list of a value stays one node long.
func wrappedVars(levels int, open, close string) string {
	var b strings.Builder
	b.WriteString("--v0: 1 1 1 1 1 1 1 1 1 1;")
	for i := 1; i <= levels; i++ {
		fmt.Fprintf(&b, "--v%d:%s%s%s;", i, open, strings.Repeat(fmt.Sprintf(" var(--v%d)", i-1), 10), close)
	}
	return b.String()
}

func TestWrappedVarExpansionIsBounded(t *testing.T) {
	for _, w := range [][2]string{{"(", ")"}, {"calc(", ")"}, {"[", "]"}} {
		start := time.Now()
		s := family(t, wrappedVars(9, w[0], w[1])+"width: calc(var(--v9))")[0]
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%s: expanding took %v", w[0], d)
		}
		if got := deepLen(s.Custom("--v9"), maxVarTokens+1); got > maxVarTokens {
			t.Errorf("%s: --v9 expands to %d nodes", w[0], got)
		}
		if got := deepLen(s.Custom("--v2"), maxVarTokens+1); got == 0 {
			t.Errorf("%s: a value under the limit became invalid", w[0])
		}
	}
}
