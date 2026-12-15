package images

import (
	"bytes"
	"encoding/binary"
	"image/jpeg"
	"testing"
)

// sof0 returns a baseline frame header of width×height gray pixels.
func sof0(width, height int) []byte {
	data := []byte{0xff, 0xc0, 0, 11, 8}
	data = binary.BigEndian.AppendUint16(data, uint16(height))
	data = binary.BigEndian.AppendUint16(data, uint16(width))
	return append(data, 1, 1, 0x11, 0)
}

var sos = []byte{0xff, 0xda, 0, 8, 1, 1, 0, 0, 63, 0}

// hiddenFrames are JPEG files whose bytes can be read as two different
// frames, depending on how the bytes between segments are walked.
func hiddenFrames() map[string][]byte {
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	soi := []byte{0xff, 0xd8}
	eoi := []byte{0xff, 0xd9}
	small, huge := join(sof0(16, 16), sos), join(sof0(65535, 65535), sos)
	app1 := func(body []byte) []byte {
		return join([]byte{0xff, 0xe1, byte((len(body) + 2) >> 8), byte(len(body) + 2)}, body)
	}
	return map[string][]byte{
		// "ff 00" is two bytes of padding for the decoder, not a segment.
		"stuffed zero": join(soi, []byte{0xff, 0x00, 0x00, 0x06}, app1(small), huge, eoi),
		// Bytes that are not a marker are skipped one by one.
		"junk": join(soi, []byte{0x00, 0x13, 0xfe}, huge, eoi),
		// Fill bytes before a marker.
		"fill": join(soi, []byte{0xff, 0xff, 0xff}, app1(small), huge, eoi),
		// A restart marker outside a scan stands alone.
		"restart": join(soi, []byte{0xff, 0xd3}, app1(small), huge, eoi),
	}
}

// The frame whose size bounds decoding is the one that the decoder reads.
func TestScanJPEGReadsTheFrameTheDecoderReads(t *testing.T) {
	for name, data := range hiddenFrames() {
		t.Run(name, func(t *testing.T) {
			config, err := jpeg.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("decoder: %v", err)
			}
			info, err := scanJPEG(data)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			if info.width != config.Width || info.height != config.Height {
				t.Fatalf("scan reads %d×%d, the decoder %d×%d", info.width, info.height, config.Width, config.Height)
			}
			// Rotating the image would decode it: too large, it is embedded
			// unchanged.
			r, err := NewRaster(name, data, Orientation{Angle: 90}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !r.unchanged || r.width != 65535 {
				t.Fatalf("got a %d×%d raster, unchanged=%t", r.width, r.height, r.unchanged)
			}
		})
	}
}

// A frame that the decoder does not read is not decoded, whatever its size.
func TestJPEGWithAnotherFrameIsNotDecoded(t *testing.T) {
	data := hiddenFrames()["stuffed zero"]
	if err := checkJPEGDecode(data, jpegInfo{width: 16, height: 16, components: 1, precision: 8}); err == nil {
		t.Fatal("a 16×16 frame was taken for the decoder's 65535×65535")
	}
	info := mustScanJPEG(t, readResource(t, "blue.jpg"))
	if err := checkJPEGDecode(readResource(t, "blue.jpg"), info); err != nil {
		t.Fatal(err)
	}
}

// Two frame headers are an error for the decoder, before any scan.
func TestScanJPEGRejectsTwoFrames(t *testing.T) {
	data := bytes.Join([][]byte{{0xff, 0xd8}, sof0(16, 16), sof0(32, 32), sos, {0xff, 0xd9}}, nil)
	if _, err := scanJPEG(data); err == nil {
		t.Fatal("scan accepted two frame headers")
	}
}

// FuzzScanJPEG checks that the frame header read without decoding is the
// one the decoder reads.
func FuzzScanJPEG(f *testing.F) {
	for _, data := range hiddenFrames() {
		f.Add(data)
	}
	for _, name := range []string{"blue.jpg", "cmyk_with_icc.jpg", "not-optimized-exif.jpg"} {
		f.Add(readResource(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		info, err := scanJPEG(data)
		if err != nil {
			return
		}
		config, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return
		}
		if info.width != config.Width || info.height != config.Height || jpegModel(info) != config.ColorModel {
			t.Fatalf("scan reads %d×%d with %d components, the decoder %d×%d %T",
				info.width, info.height, info.components, config.Width, config.Height, config.ColorModel)
		}
	})
}

// Three components are RGB for the decoder when the frame names them R, G
// and B or an Adobe segment says so, unless a JFIF segment says YCbCr.
func TestScanJPEGReadsRGBAsTheDecoder(t *testing.T) {
	sof3 := func(a, b, c byte) []byte {
		return []byte{0xff, 0xc0, 0, 17, 8, 0, 16, 0, 16, 3, a, 0x11, 0, b, 0x11, 0, c, 0x11, 0}
	}
	jfif := []byte{0xff, 0xe0, 0, 16, 'J', 'F', 'I', 'F', 0, 1, 1, 0, 0, 1, 0, 1, 0, 0}
	adobe := func(transform byte) []byte {
		return []byte{0xff, 0xee, 0, 14, 'A', 'd', 'o', 'b', 'e', 0, 100, 0, 0, 0, 0, transform}
	}
	for name, segments := range map[string][][]byte{
		"ids 123":           {sof3(1, 2, 3)},
		"ids RGB":           {sof3('R', 'G', 'B')},
		"ids RGB with JFIF": {jfif, sof3('R', 'G', 'B')},
		"Adobe transform 0": {adobe(0), sof3(1, 2, 3)},
		"Adobe transform 1": {adobe(1), sof3('R', 'G', 'B')},
	} {
		t.Run(name, func(t *testing.T) {
			data := bytes.Join(append(append([][]byte{{0xff, 0xd8}}, segments...), sos, []byte{0xff, 0xd9}), nil)
			info := mustScanJPEG(t, data)
			config, err := jpeg.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if got := jpegModel(info); got != config.ColorModel {
				t.Fatalf("scan reads %T, the decoder %T", got, config.ColorModel)
			}
		})
	}
}
