package images

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// simplePredictorFilter tries every filter of every row through predict.
func simplePredictorFilter(samples []byte, width, height, bpp int) []byte {
	stride := width * bpp
	var out []byte
	zero := make([]byte, stride)
	for y := 0; y < height; y++ {
		row := samples[y*stride : (y+1)*stride]
		prior := zero
		if y > 0 {
			prior = samples[(y-1)*stride : y*stride]
		}
		var best []byte
		bestKind, bestSum := 0, -1
		for kind := range 5 {
			cand := make([]byte, stride)
			sum := 0
			for x := range row {
				var left, upLeft byte
				if x >= bpp {
					left, upLeft = row[x-bpp], prior[x-bpp]
				}
				cand[x] = row[x] - predict(kind, left, prior[x], upLeft)
				sum += abs(int(int8(cand[x])))
			}
			if bestSum < 0 || sum < bestSum {
				best, bestKind, bestSum = cand, kind, sum
			}
		}
		out = append(append(out, byte(bestKind)), best...)
	}
	return out
}

func TestPredictorFilterPicksTheSmallestRow(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 4))
	for _, bpp := range []int{1, 2, 3, 4} {
		for _, size := range [][2]int{{1, 1}, {1, 7}, {5, 1}, {13, 11}, {64, 40}} {
			width, height := size[0], size[1]
			samples := make([]byte, width*height*bpp)
			// Smooth areas, noise and flat runs make each filter win
			// somewhere, with ties.
			for i := range samples {
				switch i / (width * bpp) % 4 {
				case 0:
					samples[i] = byte(i % 251)
				case 1:
					samples[i] = byte(rnd.Uint32())
				case 2:
					samples[i] = 7
				default:
					samples[i] = byte(i/bpp + i%bpp*40)
				}
			}
			want := simplePredictorFilter(samples, width, height, bpp)
			if got := predictorFilter(samples, width, height, bpp); !bytes.Equal(got, want) {
				t.Errorf("%d×%d, %d bytes per pixel: other filtered rows", width, height, bpp)
			}
		}
	}
}

func BenchmarkPredictorFilter(b *testing.B) {
	samples := make([]byte, 800*600*3)
	for i := range samples {
		samples[i] = byte(i*7 + i/2400)
	}
	b.SetBytes(int64(len(samples)))
	for b.Loop() {
		predictorFilter(samples, 800, 600, 3)
	}
}
