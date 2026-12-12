package layout_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestIntrinsicSizeKeywordsPixels(t *testing.T) {
	// Two atomic inlines 3px and 2px wide: max-content is the sum of both,
	// min-content the wider one, since a line can break between them.
	const content = `<span style="display:inline-block;width:3px;height:2px;vertical-align:top"></span>` +
		`<span style="display:inline-block;width:2px;height:2px;vertical-align:top"></span>`
	for _, tt := range []struct {
		name, pixels, style string
	}{
		{
			"max-content",
			`
			__________
			_BBBBB____
			_BBBBB____
			__________
			__________
			__________
			__________
			__________
			__________
			__________
			`,
			"width: max-content",
		},
		{
			"min-content",
			`
			__________
			_BBB______
			_BBB______
			_BBB______
			_BBB______
			__________
			__________
			__________
			__________
			__________
			`,
			"width: min-content",
		},
		{
			"fit-content() between the limits",
			`
			__________
			_BBBB_____
			_BBBB_____
			_BBBB_____
			_BBBB_____
			__________
			__________
			__________
			__________
			__________
			`,
			"width: fit-content(4px)",
		},
		{
			"fit-content() percentage",
			`
			__________
			_BBBB_____
			_BBBB_____
			_BBBB_____
			_BBBB_____
			__________
			__________
			__________
			__________
			__________
			`,
			"width: fit-content(50%)",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			testutil.AssertPixels(t, tt.pixels, `
			<style>
			  @page { size: 10px; margin: 1px }
			  div { font-size: 0; background: blue; `+tt.style+` }
			</style>
			<body><div>`+content+`</div>`)
		})
	}
}
