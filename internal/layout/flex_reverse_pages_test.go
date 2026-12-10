package layout

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// A reversed flex container that goes on with the next page resumes where
// the page ended: a reversed column with the items before the one that did
// not fit, a reversed row with the line that did not fit.
func TestReversedFlexContainersResumeOnTheNextPage(t *testing.T) {
	for direction, want := range map[string]string{
		"row":            "1a 1b 2i 2s 3u",
		"row-reverse":    "1a 1b 2i 2s 3u",
		"column":         "1a 1b 2i 2s 3u",
		"column-reverse": "1u 1s 2i 2b 3a",
	} {
		t.Run(direction, func(t *testing.T) {
			pages, err := paginateWithin(t, 20*time.Second, `
      <style>
        @page { size: 100px 100px; margin: 0 }
        body { margin: 0; font-family: testfont; font-size: 8px }
        section { display: flex; flex-direction: `+direction+`; flex-wrap: wrap }
        section > * { display: block; width: 100px; height: 60px }
      </style>
      <section><a>a</a><b>b</b><i>i</i><s>s</s><u>u</u></section>`)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for i, page := range pages {
				for box := range boxes.Descendants(page, true) {
					if _, ok := box.(*boxes.BlockBox); ok && len(box.Base().ElementTag) == 1 {
						got = append(got, fmt.Sprintf("%d%s", i+1, box.Base().ElementTag))
					}
				}
			}
			if got := strings.Join(got, " "); got != want {
				t.Fatalf("items on pages = %q, want %q", got, want)
			}
		})
	}
}
