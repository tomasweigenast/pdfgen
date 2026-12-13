package stream

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

func TestBlurOffsets(t *testing.T) {
	for _, sigma := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := BlurOffsets(sigma); got != nil {
			t.Errorf("BlurOffsets(%v) = %v, want nil", sigma, got)
		}
	}
	for _, tt := range []struct {
		sigma float64
		n     int
	}{{0.1, 4}, {0.5, 4}, {0.6, 8}, {1, 8}, {2, 16}, {3, 32}, {10, 32}, {1e6, 32}} {
		offsets := BlurOffsets(tt.sigma)
		if len(offsets) != tt.n {
			t.Errorf("BlurOffsets(%v) has %d offsets, want %d", tt.sigma, len(offsets), tt.n)
			continue
		}
		var sum, squares float64
		for i, d := range offsets {
			if i > 0 && !(d > offsets[i-1]) {
				t.Errorf("BlurOffsets(%v) = %v is not increasing", tt.sigma, offsets)
			}
			if mirror := offsets[len(offsets)-1-i]; math.Abs(d+mirror) > 1e-9*tt.sigma {
				t.Errorf("BlurOffsets(%v) = %v is not symmetric", tt.sigma, offsets)
			}
			sum += d
			squares += d * d
		}
		// The copies spread like the Gaussian: their mean is 0 and their
		// variance σ².
		n := float64(len(offsets))
		if math.Abs(sum/n) > 1e-9*tt.sigma || math.Abs(squares/n-tt.sigma*tt.sigma) > 1e-9*tt.sigma*tt.sigma {
			t.Errorf("BlurOffsets(%v) has mean %v and variance %v", tt.sigma, sum/n, squares/n)
		}
	}
}

func TestBlurMaskNodesGrowWithTheSamples(t *testing.T) {
	small, large := BlurMaskNodes(0.5), BlurMaskNodes(100)
	if !(small > 0 && large > small) {
		t.Errorf("BlurMaskNodes = %d for a small blur and %d for a large one", small, large)
	}
}

func TestAddBlurMask(t *testing.T) {
	if m := New(NewResources(nil), Options{}).AddBlurMask(0, 0, 10, 10, 0, func(*Stream) {}); m != nil {
		t.Errorf("a blur of 0 makes a mask")
	}

	res := NewResources(nil)
	s := New(res, Options{})
	painted := 0
	m := s.AddBlurMask(10, 20, 30, 40, 2, func(form *Stream) {
		painted++
		form.Rectangle(15, 25, 10, 10)
		form.Fill(false)
	})
	if painted != 1 {
		t.Fatalf("the coverage is painted %d times, want once", painted)
	}
	// The mask reaches past the box by the farthest copy and a pixel.
	reach := -BlurOffsets(2)[0] + 1
	if m.X != 10-reach || m.Y != 20-reach || m.Width != 30+2*reach || m.Height != 40+2*reach {
		t.Errorf("mask box = %v %v %v %v", m.X, m.Y, m.Width, m.Height)
	}
	// The mask is applied twice by the same state.
	for range 2 {
		s.PushState()
		s.UseMask(m)
		s.Rectangle(m.X, m.Y, m.Width, m.Height)
		s.Fill(false)
		s.PopState()
	}
	if n := strings.Count(string(s.Bytes()), "/"+m.state+" gs"); n != 2 {
		t.Errorf("the mask state is set %d times, want 2:\n%s", n, s.Bytes())
	}

	pdf := writer.New()
	ref := pdf.Reserve()
	if err := res.Embed(pdf, ref); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := pdf.Write(&out, writer.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	doc := out.String()
	if n := strings.Count(doc, "/S /Luminosity"); n != 2 {
		t.Errorf("got %d luminosity masks, want the vertical and the horizontal ones", n)
	}
	// The outer mask, the horizontal form, its mask and the coverage, and
	// the groups of the second halves along each axis: one for 16 copies
	// averaged by 8.
	forms := strings.Count(doc, "/Subtype /Form")
	if want := 4 + 2*(len(BlurOffsets(2))/blurChunk-1); forms != want {
		t.Errorf("got %d forms, want %d", forms, want)
	}
	// The coverage is painted once per copy, from the forms that average it.
	if n := strings.Count(doc, "Do"); n != 2*len(BlurOffsets(2))+2 {
		t.Errorf("got %d forms painted, want %d", n, 2*len(BlurOffsets(2))+2)
	}
}
