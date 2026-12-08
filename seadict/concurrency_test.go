package seadict

import (
	"bytes"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/text/wordbreak"
)

// Registering a dictionary while renderings break text of its script
// gives each rendering the file it writes alone.
func TestRegisterDuringRenderings(t *testing.T) {
	dict, err := load("data/thai.dict.gz")
	if err != nil {
		t.Fatal(err)
	}
	render := func() []byte {
		h, err := pdfgen.HTMLFromString(`<style>@page { size: 60px 400px }</style><p lang=th>ภาษาไทยเป็นภาษาที่มีระดับเสียงของคำแน่นอน</p>`)
		if err != nil {
			t.Error(err)
			return nil
		}
		var out bytes.Buffer
		if err := h.WritePDF(&out, pdfgen.Options{FontConfig: pdfgen.NewFontConfiguration()}); err != nil {
			t.Error(err)
		}
		return out.Bytes()
	}
	want := render()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				wordbreak.Register(wordbreak.Thai, func() (*wordbreak.Dictionary, error) { return dict, nil })
				return
			}
			if got := render(); !bytes.Equal(got, want) {
				t.Error("the file differs from the one written alone")
			}
		}()
	}
	wg.Wait()
}
