package images

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/jpeg"
	"math"
	"runtime"
	"testing"
)

// progressiveJPEG returns the headers of a progressive JPEG of width×height
// pixels whose components have the given sampling factors (high nibble
// horizontal, low nibble vertical), followed by a scan that cannot be
// decoded. The Go decoder allocates the whole image before reading the scan.
func progressiveJPEG(width, height int, sampling ...byte) []byte {
	be := binary.BigEndian
	data := []byte{0xff, 0xd8}
	data = append(data, 0xff, 0xdb, 0, 67, 0)
	data = append(data, bytes.Repeat([]byte{1}, 64)...)
	data = append(data, 0xff, 0xc2)
	data = be.AppendUint16(data, uint16(8+3*len(sampling)))
	data = append(data, 8)
	data = be.AppendUint16(data, uint16(height))
	data = be.AppendUint16(data, uint16(width))
	data = append(data, byte(len(sampling)))
	for i, hv := range sampling {
		data = append(data, byte(i+1), hv, 0)
	}
	// One DC table with a single one-bit code.
	data = append(data, 0xff, 0xc4, 0, 20, 0x00, 1)
	data = append(data, make([]byte, 15)...)
	data = append(data, 0)
	data = append(data, 0xff, 0xda)
	data = be.AppendUint16(data, uint16(6+2*len(sampling)))
	data = append(data, byte(len(sampling)))
	for i := range sampling {
		data = append(data, byte(i+1), 0)
	}
	data = append(data, 0, 0, 0)
	return append(data, 0xff, 0x00, 0xff, 0x01, 0xff, 0xd9)
}

// The estimate of a progressive JPEG covers the coefficients that the Go
// decoder keeps for every block until the last scan.
func TestProgressiveJPEGDecodeCost(t *testing.T) {
	for _, c := range []struct {
		name     string
		sampling []byte
	}{
		{"gray", []byte{0x11}},
		{"ycbcr444", []byte{0x11, 0x11, 0x11}},
		{"ycbcr420", []byte{0x22, 0x11, 0x11}},
		{"cmyk", []byte{0x11, 0x11, 0x11, 0x11}},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := progressiveJPEG(3000, 2000, c.sampling...)
			info, err := scanJPEG(data)
			if err != nil {
				t.Fatal(err)
			}
			// TotalAlloc counts the whole process: other goroutines can only
			// add to it, so the least of a few runs is the decoder's.
			allocated := int64(math.MaxInt64)
			for range 3 {
				var before, after runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&before)
				_, err = jpeg.Decode(bytes.NewReader(data))
				runtime.ReadMemStats(&after)
				if err == nil {
					t.Fatal("the scan decoded")
				}
				allocated = min(allocated, int64(after.TotalAlloc-before.TotalAlloc))
			}
			// The samples made from the image come on top of what the decoder
			// takes.
			if estimate := jpegDecodeCost(info); estimate < allocated {
				t.Errorf("estimate %d MiB, the decoder allocated %d MiB", estimate>>20, allocated>>20)
			}
		})
	}
}

// A progressive gray JPEG of 400 megapixels, below the limit of a baseline
// one, takes about 2.4 GB to decode.
func TestHugeProgressiveJPEGIsNotDecoded(t *testing.T) {
	data := progressiveJPEG(20000, 20000, 0x11)
	if err := checkJPEGDecodeCost(mustScanJPEG(t, data)); err == nil {
		t.Fatal("a 400-megapixel progressive JPEG is within the limit")
	}
	baseline := bytes.Clone(data)
	baseline[bytes.Index(baseline, []byte{0xff, 0xc2})+1] = 0xc0
	if err := checkJPEGDecodeCost(mustScanJPEG(t, baseline)); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	r, err := NewRaster("progressive", data, OrientationFromImage, Options{JPEGQuality: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !r.unchanged {
		t.Fatal("the progressive JPEG was decoded")
	}
}

func mustScanJPEG(t *testing.T, data []byte) jpegInfo {
	t.Helper()
	info, err := scanJPEG(data)
	if err != nil {
		t.Fatal(fmt.Errorf("scan: %w", err))
	}
	return info
}
