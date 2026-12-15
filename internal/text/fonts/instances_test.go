package fonts

import (
	"math"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// A document asking for many distinct coordinates of a variable font gets
// at most maxFaceInstances instances of it in a rendering: each one is
// embedded on its own. Past that, the closest instance made is used, with
// one warning.
func TestVariableInstancesPerRenderingAreBounded(t *testing.T) {
	defer func(n int) { maxFaceInstances = n }(maxFaceInstances)
	maxFaceInstances = 4
	logs := logging.StartCapture()
	defer logs.Close()
	fc := newTestConfiguration(t)
	if err := fc.AddFontFace(FontFaceRule{Family: "var", Src: []Source{{Value: "var-slnt.ttf"}}}, variableFetcher); err != nil {
		t.Fatal(err)
	}
	face := func(wght float64) *Face {
		d := Description{Families: []string{"var"}, Size: 20, Variations: props.FontSettings{Items: []props.FontSetting{{Tag: "wght", Value: wght}}}}
		return fc.Query(d, "en", 'A')
	}
	distinct := map[*Face]bool{}
	for w := 100.0; w <= 900; w += 0.5 {
		distinct[face(w)] = true
	}
	if len(distinct) > maxFaceInstances {
		t.Errorf("%d instances, want at most %d", len(distinct), maxFaceInstances)
	}
	// The weights first asked for keep their instances; others get the
	// closest one.
	if got := face(100).Variations[0].Value; got != 100 {
		t.Errorf("wght 100 drawn at %v", got)
	}
	if got := face(102).Variations[0].Value; math.Abs(float64(got)-102) > 1 {
		t.Errorf("wght 102 drawn at %v, want the closest instance, 101.5", got)
	}
	if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "variations") {
		t.Errorf("warnings: %q", w)
	}
	// The next rendering counts again.
	fc.Trim()
	if got := face(850).Variations[0].Value; got != 850 {
		t.Errorf("next rendering: wght 850 drawn at %v", got)
	}
}
