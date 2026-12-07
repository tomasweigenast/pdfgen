package pdfgen_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

func TestParallelEmbeddingIsDeterministic(t *testing.T) {
	dir := t.TempDir()
	var page strings.Builder
	for i := range 24 {
		img := image.NewNRGBA(image.Rect(0, 0, 40+i, 30))
		for j := range img.Pix {
			img.Pix[j] = byte(j*(i+3) + j/7)
		}
		if i%3 == 0 {
			// Opaque images have no soft mask.
			for y := range 30 {
				for x := range 40 + i {
					c := img.NRGBAAt(x, y)
					c.A = 255
					img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, 255})
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("%d.png", i)
		if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		// Each image is drawn twice, the second time in a pattern.
		fmt.Fprintf(&page, `<img src="%s"><div style="height: 20px; background: url(%s)"></div>`, name, name)
	}
	h, err := pdfgen.HTMLFromString(page.String(), pdfgen.WithBaseURL(filepath.Join(dir, "page.html")))
	if err != nil {
		t.Fatal(err)
	}
	write := func(opts pdfgen.Options) []byte {
		t.Helper()
		doc, err := h.Render(opts)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := doc.WritePDF(&out, opts); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	for _, opts := range []pdfgen.Options{{}, {OptimizeImages: true, DPI: 30}} {
		procs := runtime.GOMAXPROCS(1)
		alone := write(opts)
		runtime.GOMAXPROCS(procs)
		if got := write(opts); !bytes.Equal(got, alone) {
			t.Errorf("options %+v: the images compressed in parallel give another PDF", opts)
		}
	}
}
