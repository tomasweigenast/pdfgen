package svg_test

import (
	"encoding/base64"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// An image used twice in a document is drawn twice from the same parsed
// tree; the second drawing must paint what the first one did.
func TestSameSVGImageDrawnTwiceLooksTheSame(t *testing.T) {
	for name, c := range map[string]struct{ svg, pixels string }{
		// The black square of the mask hides what is painted under it, and
		// would show if it were drawn as a graphic.
		"mask": {
			`<mask id="m"><rect width="5" height="10" fill="white"/><rect x="5" width="5" height="10" fill="black"/></mask>
			 <rect width="10" height="10" fill="blue" mask="url(#m)"/>`,
			"BBBBBYYYYYBBBBBYYYYY",
		},
		// The cell of the pattern has ink where the shape is not, so that it
		// would show if the pattern element were drawn as a graphic.
		"pattern": {
			`<pattern id="p" width="10" height="10" patternUnits="userSpaceOnUse"><rect x="7" width="3" height="10" fill="blue"/></pattern>
			 <rect width="5" height="10" fill="url(#p)"/>`,
			"YYYYYYYYYYYYYYYYYYYY",
		},
	} {
		t.Run(name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			doc := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">` + c.svg + `</svg>`
			src := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(doc))
			row := c.pixels + "\n"
			var rows string
			for range 10 {
				rows += row
			}
			testutil.AssertPixels(t, rows, `
			  <style>
			    @page { size: 20px 10px }
			    body { margin: 0; display: flex; background: yellow }
			    img { display: block; width: 10px; height: 10px }
			  </style>
			  <img src="`+src+`"><img src="`+src+`">`)
		})
	}
}
