package computed

import (
	"fmt"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"strings"
	"testing"
	"time"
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
