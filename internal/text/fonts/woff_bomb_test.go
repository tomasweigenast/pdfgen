package fonts

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"runtime"
	"testing"

	"github.com/andybalholm/brotli"
)

// bombSize is how much the hostile streams below expand to, far more than
// the sizes their headers declare.
const bombSize = 128 << 20

func zeros(n int64) io.Reader { return io.LimitReader(zeroReader{}, n) }

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// woffBomb is a WOFF file with one table that declares about its
// compressed size but whose
// zlib stream inflates to bombSize bytes.
func woffBomb(t *testing.T) []byte {
	var comp bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&comp, zlib.DefaultCompression)
	if _, err := io.Copy(zw, zeros(bombSize)); err != nil {
		t.Fatal(err)
	}
	zw.Close()
	const front = 44 + 20
	b := make([]byte, front, front+comp.Len()+4)
	copy(b, "wOFF")
	copy(b[4:], "\x00\x01\x00\x00")
	binary.BigEndian.PutUint16(b[12:], 1)
	// The table declares a few bytes more than its compressed size, the
	// least the format allows, and keeps totalSfntSize small.
	orig := uint32(comp.Len()+4) &^ 3
	binary.BigEndian.PutUint32(b[16:], 12+16+orig) // totalSfntSize
	copy(b[44:], "zzzz")
	binary.BigEndian.PutUint32(b[48:], front)
	binary.BigEndian.PutUint32(b[52:], uint32(comp.Len()))
	binary.BigEndian.PutUint32(b[56:], orig)
	b = append(b, comp.Bytes()...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	binary.BigEndian.PutUint32(b[8:], uint32(len(b)))
	return b
}

// woff2Bomb is a WOFF2 file with one 4-byte table whose brotli stream
// expands to bombSize bytes.
func woff2Bomb(t *testing.T) []byte {
	var comp bytes.Buffer
	bw := brotli.NewWriterLevel(&comp, 1)
	if _, err := io.Copy(bw, zeros(bombSize)); err != nil {
		t.Fatal(err)
	}
	bw.Close()
	b := make([]byte, 48)
	copy(b, "wOF2")
	copy(b[4:], "\x00\x01\x00\x00")
	binary.BigEndian.PutUint16(b[12:], 1)
	binary.BigEndian.PutUint32(b[16:], 12+16+4)
	binary.BigEndian.PutUint32(b[20:], uint32(comp.Len()))
	b = append(b, 63, 'z', 'z', 'z', 'z', 4) // arbitrary tag, transform 0, origLength 4
	b = append(b, comp.Bytes()...)
	binary.BigEndian.PutUint32(b[8:], uint32(len(b)))
	return b
}

// TestDecompressBoundsInflation checks that a compressed stream inflating
// past the sizes declared in the WOFF headers is rejected without
// allocating what it expands to.
func TestDecompressBoundsInflation(t *testing.T) {
	for name, make := range map[string]func(*testing.T) []byte{"woff": woffBomb, "woff2": woff2Bomb} {
		t.Run(name, func(t *testing.T) {
			data := make(t)
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			out, err := Decompress(data)
			runtime.ReadMemStats(&after)
			if err == nil {
				t.Fatalf("Decompress accepted a %d-byte stream that inflates to %d bytes (got %d bytes)", len(data), bombSize, len(out))
			}
			if got := after.TotalAlloc - before.TotalAlloc; got > 64<<20 {
				t.Errorf("Decompress allocated %d MiB for a %d-byte input", got>>20, len(data))
			}
		})
	}
}
