package pdfgen_test

import (
	"bytes"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// cacheNotOptimized opens a page holding a text and a JPEG image whose file
// can be compressed further.
func cacheNotOptimized(t *testing.T, o ...pdfgen.SourceOption) *pdfgen.HTML {
	t.Helper()
	o = append([]pdfgen.SourceOption{pdfgen.WithBaseURL(testutil.ResourceURL(t, "not-optimized.jpg"))}, o...)
	h, err := pdfgen.HTMLFromString(`<body>a<img src="not-optimized.jpg">`, o...)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// cacheWritePDF writes h as the command line does, compressed.
func cacheWritePDF(t *testing.T, h *pdfgen.HTML, opts pdfgen.Options) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := h.WritePDF(&out, opts); err != nil {
		t.Fatalf("WritePDF: %v", err)
	}
	return out.Bytes()
}

func TestImageOptionsShrinkTheFile(t *testing.T) {
	h := cacheNotOptimized(t)
	sizes := []struct {
		name string
		opts pdfgen.Options
	}{
		{"default", pdfgen.Options{}},
		{"optimized", pdfgen.Options{OptimizeImages: true}},
		{"quality 10", pdfgen.Options{OptimizeImages: true, JPEGQuality: 10}},
		{"1 dpi", pdfgen.Options{OptimizeImages: true, JPEGQuality: 10, DPI: 1}},
	}
	prev := 0
	for i, s := range sizes {
		n := len(cacheWritePDF(t, h, s.opts))
		t.Logf("%s: %d bytes", s.name, n)
		if i > 0 && n >= prev {
			t.Errorf("%s: %d bytes, not smaller than %s (%d)", s.name, n, sizes[i-1].name, prev)
		}
		prev = n
	}
}
