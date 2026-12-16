package pdfgen_test

import (
	"bytes"
	"math"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/pdf/variants"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

// FuzzOptions writes a document with any options. Invalid ones are errors
// that write nothing; valid ones give a file that a PDF parser accepts.
func FuzzOptions(f *testing.F) {
	f.Add(0.0, 0, 0, "", []byte(nil), uint8(0), "", "")
	f.Add(2.0, 50, 96, "1.4", []byte("id"), uint8(0xff), "srgb", "a.txt")
	f.Add(-1.0, -5, -96, "2.0", []byte{0}, uint8(0x55), "device-cmyk", "../a")
	f.Add(1e-300, 1000, 1<<30, "x", []byte("é"), uint8(0xaa), "nonexistent", "é\x00")
	f.Add(1.0, 0, 13, "", []byte(nil), uint8(0x80), "", "")
	f.Add(math.MaxFloat64, 0, 0, "1.7", []byte(nil), uint8(1), "", "")
	f.Add(math.Inf(1), 0, 0, "", []byte(nil), uint8(0), "", "")
	f.Add(math.NaN(), 0, 0, "", []byte(nil), uint8(0), "", "")
	f.Add(1e9, 100, 1, "1.7", []byte(nil), uint8(0x80), "", "")
	f.Add(math.Copysign(0, -1), math.MinInt, math.MinInt, "", []byte(nil), uint8(0), "", "")
	f.Add(1.0, 1, 1, "", []byte(nil), uint8(0x80|8), "srgb", "x")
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
	api.DisableConfigDir()
	f.Fuzz(func(t *testing.T, zoom float64, quality, dpi int, version string, id []byte, flags uint8,
		intent, attachment string) {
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
			OutputIntent:        pdfgen.OutputIntent(intent),
			FontConfig:          fonts,
		}
		if attachment != "" {
			a := pdfgen.AttachmentFromString("data")
			a.Name, a.Description = attachment, attachment
			opts.Attachments = []*pdfgen.Attachment{a}
		}
		if flags&128 != 0 {
			// Every variant, and a name that is none.
			names := append(variants.Names(), version)
			opts.PDFVariant = pdfgen.PDFVariant(names[uint(dpi)%uint(len(names))])
		}
		if flags&32 != 0 {
			opts.Finisher = func(_ *pdfgen.Document, pdf *pdfwriter.PDF) error {
				pdf.Catalog().Set("Extra", pdf.Add(pdfwriter.Text(version)))
				return nil
			}
		}
		var out bytes.Buffer
		err := h.WritePDF(&out, opts)
		if math.IsNaN(zoom) || math.IsInf(zoom, 0) || zoom < 0 {
			if err == nil {
				t.Fatalf("zoom %g gave no error", zoom)
			}
		}
		if err != nil {
			if out.Len() != 0 {
				t.Fatalf("%d bytes written before the error: %v", out.Len(), err)
			}
			return
		}
		if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) || !bytes.HasSuffix(out.Bytes(), []byte("%%EOF\n")) {
			t.Fatalf("the file is not framed as a PDF file: %.20q", out.Bytes())
		}
		// A version below what the features of the file need, as the
		// output intent of a variant needs 1.1, is the choice of whoever
		// sets it, and the parser does not support every PDF 2.0 feature:
		// only the files of the versions that it validates in full are
		// parsed.
		if v := string(out.Bytes()[5:8]); v < "1.4" || v > "1.7" {
			return
		}
		conf := model.NewDefaultConfiguration()
		conf.ValidationMode = model.ValidationRelaxed
		ctx, err := api.ReadValidateAndOptimize(bytes.NewReader(out.Bytes()), conf)
		if err != nil {
			t.Fatalf("PDF parser rejects the output: %v", err)
		}
		if ctx.PageCount == 0 {
			t.Fatal("the file has no pages")
		}
	})
}
