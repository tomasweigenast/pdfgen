package layout_test

import (
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// Extreme values of flex and grid properties must lay out to finite
// geometry: a NaN or an infinity in a box is drawn as a corrupt number.
func TestFlexAndGridHostileValuesGiveFiniteGeometry(t *testing.T) {
	flexItems := `<div>a b c</div><div>d</div><div>e</div>`
	cases := map[string]string{
		"flex-grow huge":                       `<div style="display:flex;width:100px"><div style="flex-grow:1e308">a</div><div style="flex-grow:1e308">b</div></div>`,
		"flex-shrink huge":                     `<div style="display:flex;width:10px"><div style="flex-shrink:1e308;width:100px">a</div><div style="flex-shrink:1e308;width:100px">b</div></div>`,
		"flex-grow zero":                       `<div style="display:flex;width:100px"><div style="flex:0 0 auto">a</div></div>`,
		"flex-basis huge":                      `<div style="display:flex;width:100px"><div style="flex-basis:1e308px">a</div><div style="flex-basis:1e308px">b</div></div>`,
		"flex-basis percent huge":              `<div style="display:flex;width:100px"><div style="flex-basis:1e20%">a</div></div>`,
		"flex-basis percent of an auto height": `<div style="display:flex;flex-direction:column"><div style="flex-basis:200%">a</div></div>`,
		"width huge":                           `<div style="display:flex;width:1e308px"><div style="flex-grow:1">a</div><div style="flex-grow:1">b</div></div>`,
		"order extremes":                       `<div style="display:flex"><div style="order:2147483647">a</div><div style="order:-2147483648">b</div><div style="order:99999999999999999999">c</div></div>`,
		"column grow":                          `<div style="display:flex;flex-direction:column;height:50px"><div style="flex-grow:1e308">a</div><div style="flex-grow:1e308">b</div></div>`,
		"wrap wide items":                      `<div style="display:flex;flex-wrap:wrap;width:10px"><div style="width:100px">a</div><div style="width:100px">b</div><div style="min-width:1e308px">c</div></div>`,
		"gap percent huge":                     `<div style="display:flex;gap:1e20%;width:50px">` + flexItems + `</div>`,
		"rtl wrap gap":                         `<div style="display:flex;direction:rtl;flex-wrap:wrap;gap:30px;width:50px">` + flexItems + `</div>`,
		"rtl reverse":                          `<div style="display:flex;direction:rtl;flex-direction:row-reverse;justify-content:space-around;width:50px">` + flexItems + `</div>`,
		"space-between one item":               `<div style="display:flex;justify-content:space-between;width:50px"><div>a</div></div>`,
		"empty":                                `<div style="display:flex;justify-content:space-evenly;align-content:space-around;flex-wrap:wrap"></div>`,
		"fr huge":                              `<div style="display:grid;grid-template-columns:1e308fr 1e308fr;width:100px"><div>a</div><div>b</div></div>`,
		"fr tiny":                              `<div style="display:grid;grid-template-columns:1e-308fr 0fr;width:100px"><div>a</div><div>b</div></div>`,
		"fr zero rows":                         `<div style="display:grid;grid-template-rows:0fr 0fr;height:100px"><div>a</div><div>b</div></div>`,
		"fr auto height":                       `<div style="display:grid;grid-template-rows:1fr 2fr"><div>a</div><div>b</div></div>`,
		"minmax min over max":                  `<div style="display:grid;grid-template-columns:minmax(100px,10px) minmax(1e308px,1px);width:50px"><div>a</div><div>b</div></div>`,
		"minmax fr max":                        `<div style="display:grid;grid-template-columns:minmax(10px,1fr) minmax(auto,0.5fr);width:50px"><div>a</div><div>b</div></div>`,
		"grid gap huge":                        `<div style="display:grid;gap:1e308px;grid-template-columns:1fr 1fr"><div>a</div><div>b</div></div>`,
		"track huge":                           `<div style="display:grid;grid-template-columns:1e308px 1e308px;justify-content:space-evenly"><div>a</div><div>b</div></div>`,
		"fit-content":                          `<div style="display:grid;grid-template-columns:fit-content(1e308px) fit-content(0)"><div>a b c</div><div>d</div></div>`,
		"line numbers":                         `<div style="display:grid"><div style="grid-row:1000000;grid-column:-1000000">a</div><div style="grid-row:span 1000000 / 3">b</div></div>`,
		"negative lines":                       `<div style="display:grid;grid-template-columns:repeat(3,1fr)"><div style="grid-column:-1 / -3">a</div><div style="grid-column:3 / 1">b</div><div style="grid-column:2 / span 5">c</div></div>`,
		"areas":                                `<div style="display:grid;grid-template-areas:'a a' 'b .' ;"><div style="grid-area:a">a</div><div style="grid-area:b">b</div><div style="grid-area:c">c</div></div>`,
		"area names":                           `<div style="display:grid;grid-template-columns:[x-start] 10px [x-end];"><div style="grid-column:x / x">a</div><div style="grid-column:span x / 3">b</div></div>`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			for _, p := range renderWithin(t, 20*time.Second, body) {
				assertFiniteGeometry(t, p)
			}
		})
	}
}

// Two gaps of 1e308px overflow a float. The positions are infinite, as they
// are in a browser that uses floats, and the PDF writer writes a finite number
// for them; what matters here is that the layout ends, either with pages or with
// the error of pages that do not progress.
func TestFlexGapThatOverflowsTerminates(t *testing.T) {
	items := `<div>a b c</div><div>d</div><div>e</div>`
	for name, body := range map[string]string{
		"gap":          `<div style="display:flex;gap:1e308px">` + items + `</div>`,
		"wrap reverse": `<div style="display:flex;flex-wrap:wrap-reverse;gap:1e308px;width:50px">` + items + `</div>`,
		"column":       `<div style="display:flex;flex-direction:column;gap:1e308px">` + items + `</div>`,
		"grid":         `<div style="display:grid;gap:1e308px">` + items + `</div>`,
	} {
		t.Run(name, func(t *testing.T) {
			failure := &layoutError{TB: t}
			done := make(chan struct{})
			go func() {
				defer close(done)
				boxtest.RenderPages(failure, body)
			}()
			select {
			case <-done:
			case <-time.After(20 * time.Second * layout.RaceSlowdown):
				t.Fatal("layout did not finish in time")
			}
			if failure.message != "" && !failure.stalled() {
				t.Fatalf("unexpected layout error: %s", failure.message)
			}
		})
	}
}
