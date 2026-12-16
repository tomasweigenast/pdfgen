//go:build cgo && pdfgen_hb_alloc

package harfbuzz

/*
#cgo CXXFLAGS: -DHB_CUSTOM_MALLOC
#include <stdint.h>
uint64_t pdf_hb_live_bytes(void);
*/
import "C"

// LiveAllocationBytes reports the outstanding bytes requested by HarfBuzz.
func LiveAllocationBytes() (bytes uint64, tracked bool) {
	return uint64(C.pdf_hb_live_bytes()), true
}
