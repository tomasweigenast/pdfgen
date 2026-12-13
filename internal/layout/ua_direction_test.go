package layout_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// The user agent stylesheet pads lists on the inline start side, which
// direction moves to the right (CSS Logical Properties 1 §4.4).
func TestListPaddingFollowsDirection(t *testing.T) {
	tests := []struct {
		name, list  string
		left, right float64
	}{
		{"default", `<ul><li>a`, 40, 0},
		{"ltr attribute", `<ul dir=ltr><li>a`, 40, 0},
		{"rtl attribute", `<ul dir=rtl><li>a`, 0, 40},
		{"rtl style", `<ul style="direction: rtl"><li>a`, 0, 40},
		{"ltr style in rtl", `<div style="direction: rtl"><ul dir=ltr><li>a`, 40, 0},
		{"rtl style in ltr", `<div style="direction: ltr"><ul style="direction: rtl"><li>a`, 0, 40},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			doc := boxtest.FakeHTML(t, `<style>@page { size: 200px; margin: 0 }</style>`+test.list,
				boxtest.WithDefaultUA())
			page := onlyPage(t, doc.RenderPages(t))
			var list boxes.Box
			for box := range boxes.Descendants(page, true) {
				if box.Base().ElementTag == "ul" {
					list = box
					break
				}
			}
			if list == nil {
				t.Fatal("no list")
			}
			b := list.Base()
			if b.PaddingLeft != test.left || b.PaddingRight != test.right {
				t.Errorf("list padding = %g %g, want %g %g", b.PaddingLeft, b.PaddingRight, test.left, test.right)
			}
		})
	}
}
