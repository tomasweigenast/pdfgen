package fonts

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// fuzzMaxFont is the largest font the fuzzers below parse: larger inputs
// only slow the search down.
const fuzzMaxFont = 1 << 20

// FuzzColorGlyph loads arbitrary font data and builds the color image of
// one glyph from its COLR, SVG, sbix or CBDT data. Each image must stay
// within the documented limits and be a well-formed document.
func FuzzColorGlyph(f *testing.F) {
	for _, name := range []string{
		"testemoji-colr.ttf", "testemoji-colr-loops.ttf", "testemoji-svg.ttf",
		"testemoji-sbix.ttf", "testemoji-cbdt.ttf", "colr-shared-paints.ttf",
		"colr-deep-paints.ttf",
	} {
		data := readResource(f, name)
		for _, gid := range []uint16{0, 1, 2, 5} {
			f.Add(data, gid)
		}
	}
	f.Fuzz(func(t *testing.T, data []byte, gid uint16) {
		if len(data) > fuzzMaxFont {
			t.Skip()
		}
		face, err := NewFace(data, 0)
		if err != nil {
			return
		}
		if doc, ok := face.GlyphCOLR(gid); ok {
			if len(doc) > colrMaxDocument {
				t.Fatalf("COLR image of %d bytes, limit %d", len(doc), colrMaxDocument)
			}
			if err := wellFormed(doc); err != nil {
				t.Fatalf("COLR image is not well formed: %v\n%s", err, doc)
			}
		}
		if doc, ok := face.GlyphSVG(gid); ok {
			// The glyph document is the font document plus a fixed frame.
			if len(doc) > len(data)+256 {
				t.Fatalf("SVG image of %d bytes from %d bytes of font", len(doc), len(data))
			}
		}
		if png, w, h, ok := face.GlyphPNG(gid); ok && (len(png) == 0 || len(png) > len(data) || w < 0 || h < 0) {
			t.Fatalf("PNG image of %d bytes (%dx%d) from %d bytes of font", len(png), w, h, len(data))
		}
	})
}

func wellFormed(doc []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(doc))
	for {
		_, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// FuzzDecompress decodes arbitrary WOFF and WOFF2 data. Decoding must not
// allocate much more than the declared sfnt size, which the decoder caps,
// and a decoded font must be an sfnt no larger than that cap.
func FuzzDecompress(f *testing.F) {
	f.Add(readResource(f, "testfont.woff"))
	f.Add(woffOf(f, readResource(f, "testfont.otf")))
	f.Add([]byte("wOF2\x00\x01\x00\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > fuzzMaxFont {
			t.Skip()
		}
		out, err := Decompress(data)
		if err != nil {
			return
		}
		if len(data) >= 4 && string(data[:3]) == "wOF" && (data[3] == 'F' || data[3] == '2') {
			if len(out) > int(maxDecompressed) {
				t.Fatalf("decoded %d bytes, limit %d", len(out), maxDecompressed)
			}
		} else if !bytes.Equal(out, data) {
			t.Fatal("data that is not WOFF changed")
		}
	})
}

// maxDecompressed mirrors the memory cap of the WOFF decoders.
const maxDecompressed = 30 << 20

// woffOf wraps an sfnt in a WOFF file whose tables are all compressed.
func woffOf(tb testing.TB, sfnt []byte) []byte {
	n := int(binary.BigEndian.Uint16(sfnt[4:]))
	type table struct {
		tag       []byte
		orig, cmp []byte
		checksum  uint32
	}
	tables := make([]table, n)
	for i := range n {
		rec := sfnt[12+16*i:]
		off, length := binary.BigEndian.Uint32(rec[8:]), binary.BigEndian.Uint32(rec[12:])
		var buf bytes.Buffer
		zw := zlib.NewWriter(&buf)
		zw.Write(sfnt[off : off+length])
		zw.Close()
		cmp := buf.Bytes()
		if len(cmp) >= int(length) {
			cmp = sfnt[off : off+length]
		}
		tables[i] = table{rec[:4], sfnt[off : off+length], cmp, binary.BigEndian.Uint32(rec[4:])}
	}
	front := 44 + 20*n
	out := make([]byte, front)
	copy(out, "wOFF")
	copy(out[4:], sfnt[:4])
	binary.BigEndian.PutUint16(out[12:], uint16(n))
	total := 12 + 16*n
	for i, tb := range tables {
		e := out[44+20*i:]
		copy(e, tb.tag)
		binary.BigEndian.PutUint32(e[4:], uint32(len(out)))
		binary.BigEndian.PutUint32(e[8:], uint32(len(tb.cmp)))
		binary.BigEndian.PutUint32(e[12:], uint32(len(tb.orig)))
		binary.BigEndian.PutUint32(e[16:], tb.checksum)
		out = append(out, tb.cmp...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		total += (len(tb.orig) + 3) &^ 3
	}
	binary.BigEndian.PutUint32(out[8:], uint32(len(out)))
	binary.BigEndian.PutUint32(out[16:], uint32(total))
	if _, err := Decompress(out); err != nil {
		tb.Fatalf("WOFF seed does not decode: %v", err)
	}
	return out
}

// FuzzFontSettings applies arbitrary font-variation-settings and
// font-feature-settings to a variable font. Coordinates must stay within the
// normalized range, and the face must stay usable.
func FuzzFontSettings(f *testing.F) {
	f.Add("wght", 700.0, "liga", 1.0, uint8(0))
	f.Add("slnt", -12.0, "salt", 3.0, uint8(1))
	f.Add("ital", math.Inf(1), "ss01", 1e300, uint8(1))
	f.Add("wght", -1e30, "kern", -1.0, uint8(0))
	f.Add("opsz", math.Copysign(0, -1), "c2sc", 5e9, uint8(1))
	fonts := []*Face{}
	for _, name := range []string{"var-ital.ttf", "var-slnt.ttf"} {
		face, err := NewFace(mustRead(f, name), 0)
		if err != nil {
			f.Fatal(err)
		}
		fonts = append(fonts, face)
	}
	f.Fuzz(func(t *testing.T, axis string, value float64, feature string, fvalue float64, which uint8) {
		// CSS numbers are never NaN.
		if math.IsNaN(value) || math.IsNaN(fvalue) {
			t.Skip()
		}
		face := fonts[int(which)%len(fonts)]
		vars := face.VariationsFor(400, "normal", 16, props.FontSettings{Items: []props.FontSetting{{Tag: axis, Value: value}}})
		inst := face.Instance(vars)
		for _, c := range inst.GoText.Coords() {
			if c < -1<<14 || c > 1<<14 {
				t.Fatalf("normalized coordinate %d outside [-1, 1] for %q=%g", c, axis, value)
			}
		}
		feats := Features(FeatureStyle{Settings: props.FontSettings{Items: []props.FontSetting{{Tag: feature, Value: fvalue}}}})
		for _, ft := range feats {
			if ft.Value < 0 || ft.Value > maxFeatureValue {
				t.Fatalf("feature value %d out of range for %g", ft.Value, fvalue)
			}
		}
		HBFeatures(feats)
		inst.HB(16 << 10)
		inst.GoText.NominalGlyph('a')
	})
}
