package cascade_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// Every element matches every rule here, so the cost of cascading one
// element has to stay linear in the number of rules it matches.
func TestCascadeCostWithManyLayeredRules(t *testing.T) {
	var css strings.Builder
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&css, "@layer l%d;", i)
	}
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&css, "@layer l%d{*{color:red}}", i%1000)
	}
	doc, err := html.Parse(strings.NewReader("<!DOCTYPE html><style>"+css.String()+"</style><body>"+strings.Repeat("<i>x</i>", 2000)), "", "http://x/")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := cascade.ComputeAll(doc, cascade.Options{Environment: csstest.Environment(), Targets: targets.NewCollector()}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); !raceEnabled && d > 20*time.Second {
		t.Errorf("cascading took %v", d)
	}
}
