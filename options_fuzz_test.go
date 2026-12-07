package pdfgen_test

import (
	"io"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/pdf/variants"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

func FuzzOptions(f *testing.F) {
	f.Add(0.0, 0, 0, "", []byte(nil), uint8(0))
	f.Add(2.0, 50, 96, "1.4", []byte("id"), uint8(0xff))
	f.Add(-1.0, -5, -96, "2.0", []byte{0}, uint8(0x55))
	f.Add(1e-300, 1000, 1<<30, "x", []byte("é"), uint8(0xaa))
	f.Add(1.0, 0, 13, "", []byte(nil), uint8(0x80))
	h, err := pdfgen.HTMLFromString(`<meta name="a.b/é0" content="v"><style>
		@font-face { font-family: test; src: url(testfont.otf) }
		@page { size: 60px 40px; margin: 2px }
		body { font: 8px test }
	</style><p>ab <img src="pattern.png"><img src="blue.jpg"><a href="#x" id="x">c</a>`,
		pdfgen.WithBaseURL(testutil.ResourceURL(f, "pattern.png")))
	if err != nil {
		f.Fatal(err)
	}
	fonts := pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())
	f.Fuzz(func(t *testing.T, zoom float64, quality, dpi int, version string, id []byte, flags uint8) {
		opts := pdfgen.Options{
			Zoom:                zoom,
			JPEGQuality:         quality,
			DPI:                 dpi,
			PDFVersion:          version,
			PDFIdentifier:       id,
			UncompressedPDF:     flags&1 != 0,
			PresentationalHints: flags&2 != 0,
			OptimizeImages:      flags&4 != 0,
			FullFonts:           flags&8 != 0,
			Hinting:             flags&16 != 0,
			CustomMetadata:      flags&64 != 0,
			FontConfig:          fonts,
		}
		if flags&128 != 0 {
			// Every variant, and a name that is none.
			names := append(variants.Names(), version)
			opts.PDFVariant = names[uint(dpi)%uint(len(names))]
		}
		if flags&32 != 0 {
			opts.Finisher = func(_ *pdfgen.Document, pdf *pdfwriter.PDF) error {
				pdf.Catalog().Set("Extra", pdf.Add(pdfwriter.Text(version)))
				return nil
			}
		}
		// Errors are fine; panics and runaway memory are not.
		_ = h.WritePDF(io.Discard, opts)
	})
}
