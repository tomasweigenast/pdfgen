//go:build !cgo || !pdfgen_hb_alloc

package harfbuzz

// LiveAllocationBytes reports that native allocation tracking is disabled.
func LiveAllocationBytes() (bytes uint64, tracked bool) { return 0, false }
