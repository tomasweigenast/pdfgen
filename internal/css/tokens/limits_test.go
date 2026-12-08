package tokens

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

// The arguments of functions that are not math functions used to be resolved
// twice per level, which is exponential in the nesting.
func TestResolveMathNestedFunctionsIsPolynomial(t *testing.T) {
	const depth = 200
	src := strings.Repeat("f(", depth) + "calc(1px) g(2px) calc(1px + 1px)" + strings.Repeat(")", depth)
	token := syntax.ParseOneComponentValue(src, true)
	done := make(chan syntax.Node)
	go func() {
		r, _ := ResolveMath(token, nil, "", nil)
		done <- r
	}()
	select {
	case r := <-done:
		if r != nil {
			t.Fatalf("got %s, want nil (g() holds no math function)", r.Serialize())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ResolveMath did not finish")
	}

	src = strings.Repeat("f(", depth) + "calc(1px) calc(2px + 1px)" + strings.Repeat(")", depth)
	r, err := ResolveMath(syntax.ParseOneComponentValue(src, true), nil, "", nil)
	want := strings.Repeat("f(", depth) + "1px 3px" + strings.Repeat(")", depth)
	if err != nil || r == nil || r.Serialize() != want {
		t.Fatalf("got %v, %v", r, err)
	}
}
