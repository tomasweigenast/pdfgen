package images

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// pngChunk returns a PNG chunk with its length and CRC (PNG 1.5 §5.3).
func pngChunk(kind string, body []byte) []byte {
	var out bytes.Buffer
	_ = binary.Write(&out, binary.BigEndian, uint32(len(body)))
	out.WriteString(kind)
	out.Write(body)
	_ = binary.Write(&out, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(kind), body...)))
	return out.Bytes()
}

// zeroPNG returns a valid PNG of width×height pixels whose samples are all
// zero. Zero rows compress about a thousand times, so the file is small
// whatever the size of the image. colorType and depth are those of the
// IHDR chunk; a paletted image gets a one-color palette.
func zeroPNG(t testing.TB, width, height int, colorType, depth byte) []byte {
	t.Helper()
	channels := map[byte]int{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[colorType]
	rowBytes := 1 + (width*channels*int(depth)+7)/8
	var idat bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&idat, zlib.BestCompression)
	row := make([]byte, rowBytes)
	for range height {
		if _, err := zw.Write(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(height))
	ihdr[8], ihdr[9] = depth, colorType
	out := []byte("\x89PNG\r\n\x1a\n")
	out = append(out, pngChunk("IHDR", ihdr)...)
	if colorType == 3 {
		out = append(out, pngChunk("PLTE", []byte{0, 0, 0})...)
		out = append(out, pngChunk("tRNS", []byte{0x80})...)
	}
	out = append(out, pngChunk("IDAT", idat.Bytes())...)
	return append(out, pngChunk("IEND", nil)...)
}

// A small file declaring a huge image is refused before it is decoded:
// decoding it would take gigabytes for a few hundred kilobytes of input.
func TestNewRasterRejectsDecompressionBomb(t *testing.T) {
	data := zeroPNG(t, 20000, 20000, 3, 1)
	if len(data) > 200<<10 {
		t.Fatalf("bomb is %d bytes, want a small file", len(data))
	}
	if _, err := NewRaster("bomb", data, OrientationFromImage, Options{}); err == nil {
		t.Fatal("NewRaster decoded a 400-megapixel image")
	}
}

func TestDecodeCostLimit(t *testing.T) {
	for _, c := range []struct {
		width, height int
		model         color.Model
		ok            bool
	}{
		{9459, 9459, color.NRGBA64Model, true},
		{9460, 9460, color.NRGBA64Model, false},
		{11585, 11585, color.RGBAModel, true},
		{11586, 11586, color.RGBAModel, false},
		{23170, 23170, color.GrayModel, true},
		{23171, 23171, color.GrayModel, false},
		{14654, 14654, color.Palette{color.Black}, true},
		{14655, 14655, color.Palette{color.Black}, false},
		{math.MaxInt32, math.MaxInt32, color.GrayModel, false},
		{0, math.MaxInt32, color.GrayModel, true},
	} {
		err := checkDecodeCost(c.width, c.height, c.model)
		if (err == nil) != c.ok {
			t.Errorf("%d×%d %T: error %v, want ok=%t", c.width, c.height, c.model, err, c.ok)
		}
	}
}

// tinyHeaders are image files of every decoded format that declare a huge
// image in a few bytes and hold no pixel data.
func tinyHeaders(t testing.TB) map[string][]byte {
	le := binary.LittleEndian
	bmp := make([]byte, 54)
	copy(bmp, "BM")
	le.PutUint32(bmp[2:], 54)
	le.PutUint32(bmp[10:], 54)
	le.PutUint32(bmp[14:], 40)
	le.PutUint32(bmp[18:], 40000)
	le.PutUint32(bmp[22:], 40000)
	le.PutUint16(bmp[26:], 1)
	le.PutUint16(bmp[28:], 24)

	gif := []byte("GIF89a\xff\xff\xff\xff\x00\x00\x00;")

	tiff := []byte("II*\x00\x08\x00\x00\x00")
	entries := [][3]uint32{ // tag, type, value
		{256, 4, 65535}, {257, 4, 65535}, {258, 3, 8}, {259, 3, 1}, {262, 3, 1},
		{273, 4, 8}, {277, 3, 1}, {278, 4, 65535}, {279, 4, 1 << 30},
	}
	tiff = le.AppendUint16(tiff, uint16(len(entries)))
	for _, e := range entries {
		tiff = le.AppendUint16(tiff, uint16(e[0]))
		tiff = le.AppendUint16(tiff, uint16(e[1]))
		tiff = le.AppendUint32(tiff, 1)
		tiff = le.AppendUint32(tiff, e[2])
	}
	tiff = le.AppendUint32(tiff, 0)

	webp := []byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x00\x00\x00\x00")
	webp = append(webp, 0x3f, 0x9c, 0x00, 0x3f, 0x9c, 0x00) // 40000×40000
	le.PutUint32(webp[4:], uint32(len(webp)-8))

	png := zeroPNG(t, 1, 1, 6, 16)
	binary.BigEndian.PutUint32(png[16:], 65535)
	binary.BigEndian.PutUint32(png[20:], 65535)
	binary.BigEndian.PutUint32(png[29:], crc32.ChecksumIEEE(png[12:29]))

	return map[string][]byte{"bmp": bmp, "gif": gif, "tiff": tiff, "webp": webp, "png": png}
}

func TestHugeImagesAreRefusedBeforeDecoding(t *testing.T) {
	for format, data := range tinyHeaders(t) {
		t.Run(format, func(t *testing.T) {
			if _, f, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || f != format {
				t.Fatalf("header is not a valid %s header: %q, %v", format, f, err)
			}
			_, err := NewRaster(format, data, OrientationFromImage, Options{})
			if err == nil || !strings.Contains(err.Error(), "more than the limit") {
				t.Fatalf("NewRaster error = %v, want the decoding limit", err)
			}
		})
	}
}

// hugeJPEG returns a JPEG file whose frame header declares width×height
// pixels, with the scan of a small image.
func hugeJPEG(t testing.TB, width, height int) []byte {
	data := bytes.Clone(readResource(t, "blue.jpg"))
	i := bytes.Index(data, []byte{0xff, 0xc0})
	if i < 0 {
		t.Fatal("no SOF0 in blue.jpg")
	}
	binary.BigEndian.PutUint16(data[i+5:], uint16(height))
	binary.BigEndian.PutUint16(data[i+7:], uint16(width))
	return data
}

// A JPEG that would be too large to decode is embedded as it is: unlike the
// other formats, it does not have to be decoded to be embedded.
func TestHugeJPEGIsEmbeddedUnchanged(t *testing.T) {
	data := hugeJPEG(t, 65535, 65535)
	logs := testutil.CaptureLogs(t)
	r, err := NewRaster("huge", data, Orientation{Angle: 90}, Options{JPEGQuality: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !r.unchanged || r.width != 65535 || !bytes.Equal(r.jpeg, data) {
		t.Fatalf("got a %d×%d raster, unchanged=%t", r.width, r.height, r.unchanged)
	}
	// Reducing its resolution would decode it too.
	r.reduced(nil, r.pixmap, 0.001)
	got := strings.Join(logs.Messages(), "\n")
	for _, want := range []string{"embedding it unchanged", "Cannot reduce the resolution", "more than the limit"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q warning, logs:\n%s", want, got)
		}
	}
}
