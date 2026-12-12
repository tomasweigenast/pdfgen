package fonts

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// TestTableSnapshot covers the shared, copied and bounded reads of font
// tables that the color bitmap loaders rely on.
func TestTableSnapshot(t *testing.T) {
	t.Run("shares the font data", func(t *testing.T) {
		for _, tc := range []struct{ file, tag string }{
			{"testemoji-sbix.ttf", "sbix"},
			{"testemoji-cbdt.ttf", "CBDT"},
		} {
			t.Run(tc.file, func(t *testing.T) {
				raw := readResource(t, tc.file)
				face := bitmapTestFace(t, raw)
				table, err := face.loader.TableSnapshot(opentype.MustNewTag(tc.tag), uint32(len(raw)))
				if err != nil {
					t.Fatal(err)
				}
				off := bytes.Index(raw, table)
				if off < 0 || len(table) == 0 || &table[0] != &face.Raw[off] {
					t.Error("table bytes are not part of the font snapshot")
				}
			})
		}
	})

	t.Run("bounds and missing tables", func(t *testing.T) {
		raw := readResource(t, "testemoji-sbix.ttf")
		face := bitmapTestFace(t, raw)
		tag := opentype.MustNewTag("sbix")
		table, err := face.loader.TableSnapshot(tag, uint32(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := face.loader.TableSnapshot(tag, uint32(len(table))-1); err == nil {
			t.Error("a table over the limit was read")
		}
		if _, err := face.loader.TableSnapshot(tag, 0); err == nil {
			t.Error("a table of any size passed a zero limit")
		}
		if _, err := face.loader.TableSnapshot(opentype.MustNewTag("zzzz"), uint32(len(raw))); err == nil {
			t.Error("a missing table was returned")
		}
	})

	t.Run("decodes compressed tables", func(t *testing.T) {
		sfnt := readResource(t, "testemoji-sbix.ttf")
		woff := woffOf(t, sfnt)
		loaders, err := opentype.NewLoaders(bytes.NewReader(woff))
		if err != nil {
			t.Fatal(err)
		}
		if len(loaders) != 1 {
			t.Fatalf("%d fonts in the WOFF, want 1", len(loaders))
		}
		source := bitmapTestFace(t, sfnt)
		checked := 0
		for i := range int(be.Uint16(woff[12:])) {
			record := woff[44+20*i:][:20]
			compressed, original := be.Uint32(record[8:]), be.Uint32(record[12:])
			if compressed >= original {
				continue
			}
			tag := opentype.MustNewTag(string(record[:4]))
			got, err := loaders[0].TableSnapshot(tag, original)
			if err != nil {
				t.Fatalf("%s: %v", record[:4], err)
			}
			want, err := source.loader.RawTable(tag)
			if err != nil {
				t.Fatalf("%s: %v", record[:4], err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s differs from the uncompressed table", record[:4])
			}
			checked++
		}
		if checked == 0 {
			t.Fatal("the WOFF fixture has no compressed table")
		}
	})
}

// TestSbixStrikeSelection checks that the bitmap comes from the strike of the
// requested resolution: the smallest strike at or above it, or the largest.
func TestSbixStrikeSelection(t *testing.T) {
	face := bitmapTestFace(t, readResource(t, "testemoji-sbix.ttf"))
	// The strikes are 20 and 64 ppem, and the image of glyph 4 is twice as
	// wide as the one of glyph 3.
	for _, tc := range []struct {
		x, y          uint16
		width, height int
	}{
		{0, 0, 128, 64},
		{1, 1, 40, 20},
		{19, 20, 40, 20},
		{20, 20, 40, 20},
		{21, 1, 128, 64},
		{64, 64, 128, 64},
		{100, 100, 128, 64},
	} {
		t.Run(fmt.Sprintf("%dx%d", tc.x, tc.y), func(t *testing.T) {
			queried := font.NewFace(face.GoText.Font)
			queried.SetPpem(tc.x, tc.y)
			bitmap, ok := queried.GlyphDataBitmap(4)
			if !ok || bitmap.Width != tc.width || bitmap.Height != tc.height {
				t.Fatalf("glyph 4 at %dx%d = %dx%d, present %t", tc.x, tc.y, bitmap.Width, bitmap.Height, ok)
			}
			if !bytes.HasPrefix(bitmap.Data, []byte("\x89PNG\r\n\x1a\n")) {
				t.Error("bitmap is not a PNG")
			}
		})
	}
}

// TestSbixHostileStrikeDirectories checks that malformed or oversized strike
// directories leave the font usable but without the color bitmaps.
func TestSbixHostileStrikeDirectories(t *testing.T) {
	pixels := bitmapTestPNG(t, 3)
	template := readResource(t, "testemoji-sbix.ttf")
	records := [][]byte{nil, nil, nil, sbixRecord("dupe", []byte{0, 4}), sbixRecord("png ", pixels)}
	valid := sbixFixture(records)
	strikeAt := int(be.Uint32(valid[8:]))
	offsets := strikeAt + 4

	empty := make([]byte, 8)
	be.PutUint16(empty, 1)
	be.PutUint16(empty[2:], 1)

	tooMany := make([]byte, 8+4*1025)
	be.PutUint16(tooMany, 1)
	be.PutUint16(tooMany[2:], 1)
	be.PutUint32(tooMany[4:], 1025)

	two := sbixFixture(records, records)

	for _, tc := range []struct {
		name  string
		table func() []byte
	}{
		{"no strikes", func() []byte { return empty }},
		{"empty strike", func() []byte {
			return sbixFixture([][]byte{nil, nil, nil, nil, nil})
		}},
		{"too many strikes", func() []byte { return tooMany }},
		{"strike inside the directory", func() []byte {
			bad := bytes.Clone(valid)
			be.PutUint32(bad[8:], 4)
			return bad
		}},
		{"offset before the index", func() []byte {
			bad := bytes.Clone(valid)
			be.PutUint32(bad[offsets:], 4)
			return bad
		}},
		{"decreasing offsets", func() []byte {
			bad := bytes.Clone(valid)
			be.PutUint32(bad[offsets+3*4:], be.Uint32(bad[offsets+5*4:]))
			return bad
		}},
		{"offset past the strike", func() []byte {
			bad := bytes.Clone(valid)
			be.PutUint32(bad[offsets+4*4:], uint32(len(bad))+1)
			return bad
		}},
		{"overlapping strikes", func() []byte {
			bad := bytes.Clone(two)
			be.PutUint32(bad[12:], be.Uint32(bad[8:])+4)
			return bad
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			face := bitmapTestFace(t, replaceBitmapTable(bytes.Clone(template), "sbix", tc.table()))
			if _, _, _, ok := face.GlyphPNG(4); ok {
				t.Fatal("malformed strike directory returned a bitmap")
			}
			if !face.HasGlyph('E') {
				t.Error("the font is no longer usable")
			}
		})
	}
}

// TestInstalledColorBitmapCollection reads every color glyph of the faces of
// the installed emoji collection, when present: thousands of glyphs decoded
// from one shared snapshot, each read owning its bytes.
func TestInstalledColorBitmapCollection(t *testing.T) {
	const path = "/System/Library/Fonts/Apple Color Emoji.ttc"
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skipf("optional system font unavailable at %s", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	faceCount := 1
	if bytes.HasPrefix(raw, []byte("ttcf")) && len(raw) >= 12 {
		faceCount = int(be.Uint32(raw[8:]))
	}
	if faceCount < 1 || faceCount > 8 {
		t.Fatalf("%d faces in the collection", faceCount)
	}
	faces := make([]*Face, faceCount)
	for i := range faces {
		faces[i], err = NewFace(raw, i)
		if err != nil {
			t.Fatalf("face %d: %v", i, err)
		}
	}
	if faceCount > 1 {
		tag := opentype.MustNewTag("sbix")
		first, err := faces[0].loader.TableSnapshot(tag, uint32(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		second, err := faces[1].loader.TableSnapshot(tag, uint32(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		if len(first) == 0 || &first[0] != &second[0] {
			t.Fatal("the faces of the collection do not share the bitmap table")
		}
	}

	for i, face := range faces {
		t.Run(fmt.Sprintf("face%d", i), func(t *testing.T) {
			var (
				count     int
				refGID    uint16
				refBitmap []byte
				refWidth  int
				refHeight int
			)
			for gid := range 1 << 16 {
				data, width, height, ok := face.GlyphPNG(uint16(gid))
				if !ok {
					continue
				}
				cfg, err := png.DecodeConfig(bytes.NewReader(data))
				if len(data) == 0 || err != nil || cfg.Width != width || cfg.Height != height {
					t.Fatalf("glyph %d: %d bytes, %dx%d, decode %+v: %v", gid, len(data), width, height, cfg, err)
				}
				count++
				if refBitmap == nil {
					refGID, refWidth, refHeight = uint16(gid), width, height
					refBitmap = bytes.Clone(data)
					// The returned bytes must not be the face snapshot.
					data[0] ^= 0xff
				}
			}
			if count < 1000 {
				t.Fatalf("%d bitmaps in the font, want thousands", count)
			}
			again, width, height, ok := face.GlyphPNG(refGID)
			if !ok || width != refWidth || height != refHeight || !bytes.Equal(again, refBitmap) {
				t.Fatalf("glyph %d changed after its bitmap was modified", refGID)
			}
		})
	}
}
