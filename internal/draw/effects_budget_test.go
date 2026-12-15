package draw_test

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/draw"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// Each filtered or masked element is drawn in groups, a few kilobytes of
// content and memory each, and nothing bounded them: a rule and a few
// hundred kilobytes of elements made gigabytes. The groups are charged to
// the budget of drawn nodes of the document, and past it the elements are
// drawn without their filter and mask.
func TestEffectGroupsAreChargedToTheDocumentBudget(t *testing.T) {
	for name, css := range map[string]string{
		"filter":       "filter: blur(2px) drop-shadow(1px 1px red)",
		"color filter": "filter: grayscale(1)",
		"mask":         "mask-image: linear-gradient(black, transparent)",
	} {
		t.Run(name, func(t *testing.T) {
			pages := rendertest.Pages(t, `<style>@page{size:40px 20px} span{`+css+`}</style><p><span>a</span> <span>b</span>`)
			drawWith := func(left int) []byte {
				s := stream.New(stream.NewResources(nil), stream.Options{Logger: slog.New(slog.DiscardHandler)})
				s.ChargeNodes(stream.MaxDrawnNodes - left)
				draw.DrawPage(s, pages[0])
				return s.Bytes()
			}
			within := drawWith(1 << 16)
			if !bytes.Contains(within, []byte(" Do")) {
				t.Fatal("the effects are not drawn within the budget")
			}
			past := drawWith(0)
			if bytes.Contains(past, []byte(" Do")) {
				t.Errorf("groups drawn past the budget:\n%s", past)
			}
		})
	}
}
