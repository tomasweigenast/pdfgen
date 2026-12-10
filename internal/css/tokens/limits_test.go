package tokens

import (
	"math"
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

// Integral results beyond the int range keep their value in the
// representation, and the int value saturates on every platform.
func TestTokenizeHugeIntegers(t *testing.T) {
	for _, tt := range []struct {
		src     string
		value   float64
		integer int
	}{
		{"calc(1e300)", 1e300, math.MaxInt},
		{"calc(-1e300)", -1e300, math.MinInt},
		{"calc(1e300px)", 1e300, math.MaxInt},
	} {
		r, err := ResolveMath(syntax.ParseOneComponentValue(tt.src, true), nil, "", nil)
		if err != nil || r == nil {
			t.Fatalf("%s: %v", tt.src, err)
		}
		n, _ := numeric(r)
		reparsed, _ := numeric(syntax.ParseOneComponentValue(r.Serialize(), true))
		if reparsed == nil || reparsed.Value != tt.value || n.IntValue != tt.integer {
			t.Errorf("%s: serialized as %q, int value %d", tt.src, r.Serialize(), n.IntValue)
		}
	}
}
