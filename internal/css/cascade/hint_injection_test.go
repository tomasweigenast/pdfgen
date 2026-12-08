package cascade_test

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// An attribute value is data: whatever it holds, it must only give the value
// of the property its attribute stands for, never other declarations.
func TestAttributeValuesCannotInjectDeclarations(t *testing.T) {
	for name, body := range map[string]string{
		"id":     `<p id='a";color:red;--x:"b'>text</p>`,
		"lang":   `<p lang='a";color:red;--x:"b'>text</p>`,
		"name":   `<a name='a";color:red;--x:"b'>text</a>`,
		"escape": `<p id='a\' lang='";color:red;--x:"'>text</p>`,
		"hints":  `<font color='red;color:red' size='1;color:red'>text</font><table bgcolor='red;color:red' background='x);color:red'><tr><td>c</table>`,
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := html.Parse(strings.NewReader("<!DOCTYPE html><body>"+body), "", "http://x/")
			if err != nil {
				t.Fatal(err)
			}
			env := csstest.Environment()
			sf, err := cascade.ComputeAll(doc, cascade.Options{Environment: env, Targets: targets.NewCollector(), PresentationalHints: true})
			if err != nil {
				t.Fatal(err)
			}
			for _, el := range doc.Elements() {
				if got := sf.Get(el, "").Color(); rgba(got) != [4]float64{0, 0, 0, 1} {
					if el.LocalName() == "font" {
						continue
					}
					t.Errorf("<%s> color = %+v, an attribute injected a declaration", el.LocalName(), got)
				}
			}
		})
	}
}
