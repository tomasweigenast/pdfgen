package exif

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// The marker walk of JPEG files and the chunk walk of WebP files skip
// what they must and stop, without the TIFF data, at whatever ends them or
// is malformed.
func TestFindInUnusualContainers(t *testing.T) {
	tiff := tiffWith(binary.BigEndian, 6, 3, 1)
	app1 := jpegWith(tiff)[8:] // from the APP1 marker on
	soi := []byte{0xff, 0xd8}
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

	// An odd-sized chunk is padded to an even size before the EXIF chunk.
	oddChunk := []byte("RIFF\x00\x00\x00\x00WEBPICCP\x03\x00\x00\x00abc\x00EXIF")
	oddChunk = binary.LittleEndian.AppendUint32(oddChunk, uint32(len(tiff)))
	oddChunk = append(oddChunk, tiff...)

	for _, c := range []struct {
		name string
		data []byte
		ok   bool
	}{
		{"fill bytes before a marker", join(soi, []byte{0xff, 0xff, 0xff}, app1[1:]), true},
		{"standalone markers", join(soi, []byte{0xff, 0x01, 0xff, 0xd0}, app1), true},
		{"start of scan first", join(soi, []byte{0xff, 0xda, 0, 2}, app1), false},
		{"end of image first", join(soi, []byte{0xff, 0xd9}, app1), false},
		{"not a marker", join(soi, []byte{0x00, 0xe1}, app1), false},
		{"segment past the end", join(soi, []byte{0xff, 0xe1, 0xff, 0xff, 'E'}), false},
		{"segment size below 2", join(soi, []byte{0xff, 0xe1, 0, 1}, app1), false},
		{"odd WebP chunk", oddChunk, true},
		{"WebP chunk past the end", []byte("RIFF\x00\x00\x00\x00WEBPEXIF\xff\x00\x00\x00II"), false},
		{"WebP without EXIF", []byte("RIFF\x00\x00\x00\x00WEBPVP8 \x02\x00\x00\x00ab"), false},
	} {
		got, ok := Find(c.data)
		if ok != c.ok || ok && !bytes.Equal(got, tiff) {
			t.Errorf("%s: Find = %d bytes, %t; want %t", c.name, len(got), ok, c.ok)
		}
	}
}
