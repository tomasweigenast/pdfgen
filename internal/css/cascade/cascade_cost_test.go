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
	cascadeTime := func(layered bool) time.Duration {
		var css strings.Builder
		for i := 0; i < 1000; i++ {
			fmt.Fprintf(&css, "@layer l%d;", i)
		}
		for i := 0; i < 3000; i++ {
			if layered {
				fmt.Fprintf(&css, "@layer l%d{*{color:red}}", i%1000)
			} else {
				css.WriteString("*{color:red}")
			}
		}
		doc, err := html.Parse(strings.NewReader("<!DOCTYPE html><style>"+css.String()+"</style><body>"+strings.Repeat("<i>x</i>", 2000)), "", "http://x/")
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := cascade.ComputeAll(doc, cascade.Options{Environment: csstest.Environment(), Targets: targets.NewCollector()}); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	// Layers add a constant cost to each rule: the same rules out of any
	// layer give the scale. A cost quadratic in the layers is about eight
	// times as much here.
	plain := cascadeTime(false)
	layered := cascadeTime(true)
	if !raceEnabled && layered > 3*plain+time.Second {
		t.Errorf("cascading layered rules took %v, %v without layers", layered, plain)
	}
}
