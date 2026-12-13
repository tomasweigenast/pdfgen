package fonts

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// The metrics recorded for W2 are in thousandths of an em, so they do not
// depend on the size the code was first measured at.
func TestVerticalAdvanceIsSizeIndependent(t *testing.T) {
	_, f := verticalRegistry(t, false)
	comma := f.CID(12)
	if got := f.VerticalAdvance(comma, 40); got != 1000 {
		t.Fatalf("advance at 40 px = %v, want 1000", got)
	}
	if got := f.VerticalAdvance(comma, 80); got != 1000 {
		t.Errorf("advance at 80 px = %v, want 1000", got)
	}
	if vx, vy := f.VerticalOrigin(comma); vx != 500 || vy != 930 {
		t.Errorf("origin after remeasuring = (%v, %v), want (500, 930)", vx, vy)
	}

	a := f.CID(2)
	if got := f.VerticalAdvance(a, 40); got != 800 {
		t.Fatalf("advance of A at 40 px = %v, want 800", got)
	}
	if got := f.VerticalAdvance(a, 10); got != 800 {
		t.Errorf("advance of A at 10 px = %v, want 800", got)
	}
}

// W2 lists runs of consecutive codes: a first code, then a triple of w1, vx
// and vy for each code.
func TestVerticalArrayGroupsConsecutiveCodes(t *testing.T) {
	got := verticalArray(map[uint16]vmetric{
		2: {w1: -800, vx: 300, vy: 880},
		3: {w1: -700, vx: 300, vy: 880},
		7: {w1: -1000, vx: 500, vy: 930},
	})
	want := writer.Array{
		writer.Int(2),
		writer.Array{
			writer.Real(-800), writer.Real(300), writer.Real(880),
			writer.Real(-700), writer.Real(300), writer.Real(880),
		},
		writer.Int(7),
		writer.Array{writer.Real(-1000), writer.Real(500), writer.Real(930)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("W2 = %v, want %v", got, want)
	}
}

func TestVerticalArrayEmpty(t *testing.T) {
	if got := verticalArray(nil); got != nil {
		t.Errorf("W2 of no metrics = %v, want nil", got)
	}
}

// The codes shown only in vertical writing are in the CIDSet that PDF/A-1
// requires of subsets.
func TestCIDSetHasTheCodesOfVerticalWriting(t *testing.T) {
	got := cidSet(map[uint16]float64{1: 1}, map[uint16]vmetric{1: {}, 10: {w1: -1000}})
	if want := []byte{0x40, 0x20}; !bytes.Equal(got, want) {
		t.Errorf("cidSet = %08b, want %08b", got, want)
	}
}
