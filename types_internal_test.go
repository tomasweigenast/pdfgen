package pdfgen

import (
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/variants"
)

// Every PDF variant has a constant, and every constant is a variant.
func TestPDFVariantConstantsMatchTheVariants(t *testing.T) {
	constants := []PDFVariant{
		PDFA1B, PDFA2B, PDFA3B, PDFA2U, PDFA3U, PDFA4U, PDFA1A, PDFA2A, PDFA3A, PDFA4E, PDFA4F,
		PDFUA1, PDFUA2, PDFX1A, PDFX3, PDFX4, PDFX5G, PDFDebug,
	}
	names := variants.Names()
	got := stringsOf(constants)
	slices.Sort(names)
	slices.Sort(got)
	if !slices.Equal(got, names) {
		t.Errorf("constants %q, variants %q", got, names)
	}
}
