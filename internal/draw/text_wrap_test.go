package draw_test

import (
	"fmt"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestTextWrapBalancePixels(t *testing.T) {
	const page = `
	<style>
	  @page { size: 16px 4px; margin: 0 }
	  body { margin: 0; color: red; font-family: testfont; font-size: 2px; line-height: 1 }
	  p { margin: 0; %s }
	</style>
	<p>aaaa bbb cc`
	tests := []struct {
		name, style, pixels string
	}{
		{"auto", "text-wrap: auto", `
			RRRRRRRR__RRRRRR
			RRRRRRRR__RRRRRR
			RRRR____________
			RRRR____________
		`},
		{"balance", "text-wrap: balance", `
			RRRRRRRR________
			RRRRRRRR________
			RRRRRR__RRRR____
			RRRRRR__RRRR____
		`},
		{"balance centered", "text-wrap: balance; text-align: center", `
			____RRRRRRRR____
			____RRRRRRRR____
			__RRRRRR__RRRR__
			__RRRRRR__RRRR__
		`},
		{"nowrap", "text-wrap: nowrap", `
			RRRRRRRR__RRRRRR
			RRRRRRRR__RRRRRR
			________________
			________________
		`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			testutil.AssertPixels(t, tt.pixels, fmt.Sprintf(page, tt.style))
		})
	}
}

func TestTextWrapBalanceTitlePixels(t *testing.T) {
	const page = `
	<style>
	  @page { size: 16px 4px; margin: 0 }
	  body { margin: 0; color: red; font-family: testfont; font-size: 2px; line-height: 1 }
	  h2 { margin: 0; font-size: 2px; line-height: 1; text-wrap: balance }
	</style>
	<h2>aaaa bbb cc`
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RRRRRRRR________
		RRRRRRRR________
		RRRRRR__RRRR____
		RRRRRR__RRRR____
	`, page)
}
