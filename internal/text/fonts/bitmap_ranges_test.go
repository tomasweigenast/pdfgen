package fonts

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

var be = binary.BigEndian

func bitmapTestPNG(t testing.TB, width int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewGray(image.Rect(0, 0, width, 1))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func replaceBitmapTable(data []byte, tag string, table []byte) []byte {
	for i := range int(be.Uint16(data[4:])) {
		record := data[12+16*i:][:16]
		if string(record[:4]) == tag {
			be.PutUint32(record[8:], uint32(len(data)))
			be.PutUint32(record[12:], uint32(len(table)))
			return append(data, table...)
		}
	}
	panic("missing fixture table: " + tag)
}

func bitmapTestFace(t *testing.T, data []byte) *Face {
	t.Helper()
	face, err := NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

func sbixFixture(strikes ...[][]byte) []byte {
	const numGlyphs = 5
	out := make([]byte, 8+4*len(strikes))
	be.PutUint16(out, 1)
	be.PutUint16(out[2:], 1)
	be.PutUint32(out[4:], uint32(len(strikes)))
	for j, records := range strikes {
		be.PutUint32(out[8+4*j:], uint32(len(out)))
		strike := make([]byte, 4+4*(numGlyphs+1))
		be.PutUint16(strike, uint16(12*(j+1)))
		for i, record := range records {
			be.PutUint32(strike[4+4*i:], uint32(len(strike)))
			strike = append(strike, record...)
		}
		be.PutUint32(strike[4+4*numGlyphs:], uint32(len(strike)))
		out = append(out, strike...)
	}
	return out
}

func sbixRecord(tag string, data []byte) []byte {
	raw := make([]byte, 8, 8+len(data))
	copy(raw[4:], tag)
	return append(raw, data...)
}

func TestInstalledGlyphPNGOwnsItsBytes(t *testing.T) {
	want := bitmapTestPNG(t, 4)
	table := sbixFixture([][]byte{nil, nil, nil, sbixRecord("png ", want), nil})
	raw := replaceBitmapTable(readResource(t, "testemoji-sbix.ttf"), "sbix", table)
	path := filepath.Join(t.TempDir(), "emoji.ttf")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	face := faceAt(NewFontConfiguration(WithoutSystemFonts()), path, 0)
	if face == nil {
		t.Fatal("the installed face was not loaded")
	}
	snapshot, err := face.loader.TableSnapshot(opentype.MustNewTag("sbix"), uint32(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	offset := bytes.Index(snapshot, want)
	data, _, _, ok := face.GlyphPNG(3)
	if offset < 0 || !ok || !bytes.Equal(data, want) || &data[0] == &snapshot[offset] {
		t.Fatal("the exported PNG did not get independent storage")
	}
	runtime.KeepAlive(face)
}

func TestSbixRangesAndDuplicates(t *testing.T) {
	narrow, wide := bitmapTestPNG(t, 2), bitmapTestPNG(t, 4)
	first := [][]byte{nil, nil, nil, sbixRecord("dupe", []byte{0, 4}), sbixRecord("png ", narrow)}
	second := [][]byte{nil, nil, nil, sbixRecord("png ", wide), nil}
	table := sbixFixture(first, second)
	template := readResource(t, "testemoji-sbix.ttf")
	face := bitmapTestFace(t, replaceBitmapTable(bytes.Clone(template), "sbix", table))
	small := font.NewFace(face.GoText.Font)
	small.SetPpem(12, 12)
	if got, ok := small.GlyphDataBitmap(3); !ok || got.Width != 2 || !bytes.Equal(got.Data, narrow) {
		t.Fatalf("duplicate at 12 ppem = %+v, present %t", got, ok)
	}
	got, w, _, ok := face.GlyphPNG(3)
	if !ok || w != 4 || !bytes.Equal(got, wide) {
		t.Fatalf("largest strike returned %d px, present %t", w, ok)
	}
	if _, _, _, ok := face.GlyphPNG(4); ok {
		t.Error("empty glyph in the largest strike returned a bitmap")
	}

	for _, name := range []string{"cycle", "short duplicate", "missing target", "cross strike", "extreme offset", "short record", "record limit"} {
		t.Run(name, func(t *testing.T) {
			strike := [][]byte{nil, nil, nil, sbixRecord("dupe", []byte{0, 4}), sbixRecord("png ", narrow)}
			switch name {
			case "cycle":
				strike[4] = sbixRecord("dupe", []byte{0, 3})
			case "short duplicate":
				strike[3] = sbixRecord("dupe", []byte{0})
			case "missing target":
				strike[4] = nil
			case "short record":
				strike[3] = make([]byte, 7)
			case "record limit":
				strike[3] = sbixRecord("png ", append(bytes.Clone(narrow), make([]byte, 16<<20)...))
			}
			bad := sbixFixture(strike)
			if name == "cross strike" {
				bad = sbixFixture(strike, strike)
				be.PutUint32(bad[16+24:], be.Uint32(bad[12:])-16+1)
			}
			if name == "extreme offset" {
				be.PutUint32(bad[12+24:], ^uint32(0))
			}
			face := bitmapTestFace(t, replaceBitmapTable(bytes.Clone(template), "sbix", bad))
			if _, _, _, ok := face.GlyphPNG(3); ok {
				t.Fatal("malformed bitmap was returned")
			}
		})
	}
}

// cbdtFixture has one strike and one subtable. Glyph 3 has image data and
// glyph 4 is absent in the offset and sparse formats.
func cbdtFixture(index, format uint16, pngData []byte) (loc, data []byte) {
	record := []byte{1, 3, 0, 0, 3}
	switch format {
	case 18:
		record = append(record, 0, 0, 0)
	case 19:
		record = record[:0]
	}
	record = be.AppendUint32(record, uint32(len(pngData)))
	record = append(record, pngData...)
	size := uint32(len(record))
	loc = make([]byte, 72)
	be.PutUint16(loc, 3)
	be.PutUint32(loc[4:], 1)
	be.PutUint32(loc[8:], 56)
	be.PutUint32(loc[16:], 1)
	be.PutUint16(loc[48:], 3)
	be.PutUint16(loc[50:], 4)
	loc[52], loc[53], loc[54] = 12, 12, 32
	be.PutUint16(loc[56:], 3)
	be.PutUint16(loc[58:], 4)
	be.PutUint32(loc[60:], 8)
	be.PutUint16(loc[64:], index)
	be.PutUint16(loc[66:], format)
	be.PutUint32(loc[68:], 4)
	switch index {
	case 1:
		for _, offset := range []uint32{0, size, size} {
			loc = be.AppendUint32(loc, offset)
		}
	case 2, 5:
		loc = be.AppendUint32(loc, size)
		loc = append(loc, 1, 3, 0, 0, 3, 0, 0, 0)
		if index == 5 {
			loc = be.AppendUint32(loc, 1)
			loc = be.AppendUint16(loc, 3)
		}
	case 3:
		for _, offset := range []uint16{0, uint16(size), uint16(size)} {
			loc = be.AppendUint16(loc, offset)
		}
	case 4:
		loc = be.AppendUint32(loc, 1)
		for _, word := range []uint16{3, 0, 0xffff, uint16(size)} {
			loc = be.AppendUint16(loc, word)
		}
	}
	be.PutUint32(loc[12:], uint32(len(loc)-56))
	return loc, append([]byte{0, 3, 0, 0}, record...)
}

func TestCBDTIndexFormats(t *testing.T) {
	pixels := bitmapTestPNG(t, 3)
	template := readResource(t, "testemoji-cbdt.ttf")
	for _, tt := range []struct {
		index, image uint16
	}{
		{index: 1, image: 17},
		{index: 2, image: 19},
		{index: 3, image: 18},
		{index: 4, image: 17},
		{index: 5, image: 19},
	} {
		t.Run(fmt.Sprintf("index%d", tt.index), func(t *testing.T) {
			loc, data := cbdtFixture(tt.index, tt.image, pixels)
			raw := replaceBitmapTable(bytes.Clone(template), "CBLC", loc)
			face := bitmapTestFace(t, replaceBitmapTable(raw, "CBDT", data))
			got, w, h, ok := face.GlyphPNG(3)
			if !ok || w != 3 || h != 1 || !bytes.Equal(got, pixels) {
				t.Fatalf("glyph 3 returned %dx%d, present %t", w, h, ok)
			}
			if _, _, _, ok := face.GlyphPNG(4); ok {
				t.Error("absent glyph returned data")
			}
		})
	}
}

func TestCBDTBounds(t *testing.T) {
	pixels := bitmapTestPNG(t, 3)
	template := readResource(t, "testemoji-cbdt.ttf")
	for _, name := range []string{"record offset", "record length", "payload length", "fixed size", "sparse count", "strike count", "repeated indexes"} {
		t.Run(name, func(t *testing.T) {
			index, format := uint16(1), uint16(17)
			if name == "fixed size" {
				index, format = 2, 19
			}
			if name == "sparse count" {
				index = 4
			}
			loc, data := cbdtFixture(index, format, pixels)
			switch name {
			case "record offset":
				be.PutUint32(loc[68:], ^uint32(0))
			case "record length":
				be.PutUint32(loc[76:], ^uint32(0))
			case "payload length":
				be.PutUint32(data[9:], ^uint32(0))
			case "fixed size", "sparse count":
				be.PutUint32(loc[72:], ^uint32(0))
			case "strike count":
				be.PutUint32(loc[4:], ^uint32(0))
			case "repeated indexes":
				// 32 references to the same 65,537-entry offset array.
				const count, start = 32, 56 + 32*8
				loc = append(loc[:56], make([]byte, count*8+8+(65536+1)*4)...)
				be.PutUint32(loc[16:], count)
				for j := range count {
					record := loc[56+j*8:]
					be.PutUint16(record[2:], 65535)
					be.PutUint32(record[4:], start-56)
				}
				be.PutUint16(loc[start:], 1)
				be.PutUint16(loc[start+2:], format)
				be.PutUint32(loc[start+4:], 4)
				for gid := 4; gid <= 65536; gid++ {
					be.PutUint32(loc[start+8+4*gid:], uint32(len(data)-4))
				}
			}
			raw := replaceBitmapTable(bytes.Clone(template), "CBLC", loc)
			face := bitmapTestFace(t, replaceBitmapTable(raw, "CBDT", data))
			if _, _, _, ok := face.GlyphPNG(3); ok {
				t.Fatal("malformed bitmap was returned")
			}
		})
	}
}

func TestBitmapSnapshotSharedFace(t *testing.T) {
	for _, resource := range []string{"testemoji-sbix.ttf", "testemoji-cbdt.ttf"} {
		t.Run(resource, func(t *testing.T) {
			face := bitmapTestFace(t, readResource(t, resource))
			want, _, _, ok := face.GlyphPNG(3)
			if !ok {
				t.Fatal("no reference bitmap")
			}
			snapshot := bytes.Clone(face.Raw)
			tag := "sbix"
			if resource == "testemoji-cbdt.ttf" {
				tag = "CBDT"
			}
			table, err := face.loader.TableSnapshot(opentype.MustNewTag(tag), uint32(len(snapshot)))
			if err != nil {
				t.Fatal(err)
			}
			off := bytes.Index(snapshot, table)
			if off < 0 || len(table) == 0 || &table[0] != &face.Raw[off] {
				t.Fatal("bitmap table does not share the font snapshot")
			}
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					for range 32 {
						got, _, _, ok := face.GlyphPNG(3)
						if !ok || !bytes.Equal(got, want) {
							t.Error("shared face returned a different bitmap")
							return
						}
						got[0] ^= 0xff
					}
				})
			}
			wg.Wait()
			if !bytes.Equal(face.Raw, snapshot) {
				t.Error("font snapshot changed")
			}
		})
	}
}

func TestInstalledColorBitmap(t *testing.T) {
	for _, paths := range [][]string{
		{"/System/Library/Fonts/Apple Color Emoji.ttc"},
		{
			"/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf",
			"/usr/share/fonts/noto/NotoColorEmoji.ttf",
			"/usr/local/share/fonts/NotoColorEmoji.ttf",
			filepath.Join(os.Getenv("HOME"), "Library/Fonts/NotoColorEmoji.ttf"),
		},
	} {
		t.Run(filepath.Base(paths[0]), func(t *testing.T) {
			for _, path := range paths {
				raw, err := os.ReadFile(path)
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				face := bitmapTestFace(t, raw)
				gid, ok := face.GoText.NominalGlyph('😃')
				if !ok {
					t.Fatal("installed font lacks the emoji glyph")
				}
				data, w, h, ok := face.GlyphPNG(uint16(gid))
				cfg, err := png.DecodeConfig(bytes.NewReader(data))
				if !ok || err != nil || cfg.Width != w || cfg.Height != h {
					t.Fatalf("installed bitmap %dx%d, present %t, decode %+v: %v", w, h, ok, cfg, err)
				}
				return
			}
			t.Skipf("optional system font unavailable at %v", paths)
		})
	}
}

func TestBitmapRangesInWOFF(t *testing.T) {
	for _, resource := range []string{"testemoji-sbix.ttf", "testemoji-cbdt.ttf"} {
		t.Run(resource, func(t *testing.T) {
			raw := readResource(t, resource)
			want, _, _, ok := bitmapTestFace(t, raw).GlyphPNG(3)
			if !ok {
				t.Fatal("no reference bitmap")
			}
			woff := woffOf(t, raw)
			// Exercise decoding directly from WOFF and after conversion to SFNT.
			path := filepath.Join(t.TempDir(), "bitmap.woff")
			if err := os.WriteFile(path, woff, 0600); err != nil {
				t.Fatal(err)
			}
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			original, parseErr := font.ParseTTF(file)
			closeErr := file.Close()
			if parseErr != nil || closeErr != nil {
				t.Fatalf("reading WOFF: %v, closing: %v", parseErr, closeErr)
			}
			decoded := bitmapTestFace(t, woff)
			for _, face := range []*font.Face{original, decoded.GoText} {
				got, ok := face.GlyphDataBitmap(3)
				if !ok || !bytes.Equal(got.Data, want) {
					t.Error("WOFF bitmap differs from the SFNT bitmap")
				}
			}
		})
	}
}

func FuzzBitmapRanges(f *testing.F) {
	sbixBase := readResource(f, "testemoji-sbix.ttf")
	cbdtBase := readResource(f, "testemoji-cbdt.ttf")
	pixels := bitmapTestPNG(f, 3)
	sbix := sbixFixture([][]byte{nil, nil, nil, sbixRecord("dupe", []byte{0, 4}), sbixRecord("png ", pixels)})
	f.Add(true, sbix, []byte{}, uint16(3))
	for index := uint16(1); index <= 5; index++ {
		format := uint16(17)
		if index == 2 || index == 5 {
			format = 19
		}
		loc, data := cbdtFixture(index, format, pixels)
		f.Add(false, loc, data, uint16(3))
	}
	f.Fuzz(func(t *testing.T, sbix bool, table, cbdt []byte, gid uint16) {
		if len(table) > 256<<10 || len(cbdt) > 256<<10 {
			return
		}
		var raw []byte
		if sbix {
			raw = replaceBitmapTable(bytes.Clone(sbixBase), "sbix", table)
		} else {
			raw = replaceBitmapTable(bytes.Clone(cbdtBase), "CBLC", table)
			raw = replaceBitmapTable(raw, "CBDT", cbdt)
		}
		face := bitmapTestFace(t, raw)
		face.GlyphPNG(gid)
	})
}
