//go:build !cgo || !pdfgen_hb_alloc

package harfbuzz

import "testing"

func TestLiveAllocationBytesDisabled(t *testing.T) {
	if live, tracked := LiveAllocationBytes(); live != 0 || tracked {
		t.Fatalf("LiveAllocationBytes = (%d, %t), want (0, false)", live, tracked)
	}
}
