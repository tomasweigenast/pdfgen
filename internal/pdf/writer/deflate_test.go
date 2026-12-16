package writer

import (
	"bytes"
	"compress/zlib"
	"math/rand/v2"
	"sync"
	"testing"
)

func freshDeflate(b []byte) []byte {
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return buf.Bytes()
}

func deflateInputs() [][]byte {
	r := rand.New(rand.NewPCG(1, 2))
	var inputs [][]byte
	for _, n := range []int{0, 1, 100, 5000, 70000, 300000} {
		random := make([]byte, n)
		for i := range random {
			random[i] = byte(r.IntN(256))
		}
		inputs = append(inputs, random, bytes.Repeat([]byte("0 0 m 10 10 l S\n"), n/16+1))
	}
	return inputs
}

func TestDeflateGivesTheSameDataAsAFreshWriter(t *testing.T) {
	inputs := deflateInputs()
	for round := range 3 {
		for i, in := range inputs {
			if got, want := deflate(in, DefaultCompressionLevel), freshDeflate(in); !bytes.Equal(got, want) {
				t.Fatalf("round %d, input %d: %d bytes, want %d", round, i, len(got), len(want))
			}
		}
	}
}

func TestDeflateConcurrently(t *testing.T) {
	inputs := deflateInputs()
	want := make([][]byte, len(inputs))
	for i, in := range inputs {
		want[i] = freshDeflate(in)
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for k := range 2 * len(inputs) {
				i := (g + k) % len(inputs)
				if got := deflate(inputs[i], DefaultCompressionLevel); !bytes.Equal(got, want[i]) {
					t.Errorf("input %d: different data", i)
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkDeflate(b *testing.B) {
	in := bytes.Repeat([]byte("0 0 m 10 10 l S\n"), 100)
	b.ReportAllocs()
	for b.Loop() {
		deflate(in, DefaultCompressionLevel)
	}
}
