package fonts

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
)

// collection returns a font collection of count fonts that share the tables
// of the test font.
func collection(t *testing.T, count int) []byte {
	t.Helper()
	otf := readResource(t, "testfont.otf")
	header := 12 + 4*count
	var out bytes.Buffer
	out.WriteString("ttcf")
	_ = binary.Write(&out, binary.BigEndian, uint32(0x00010000))
	_ = binary.Write(&out, binary.BigEndian, uint32(count))
	for range count {
		_ = binary.Write(&out, binary.BigEndian, uint32(header))
	}
	font := bytes.Clone(otf)
	// Table offsets count from the start of the collection.
	tables := int(binary.BigEndian.Uint16(font[4:]))
	for i := range tables {
		at := 12 + 16*i + 8
		binary.BigEndian.PutUint32(font[at:], binary.BigEndian.Uint32(font[at:])+uint32(header))
	}
	out.Write(font)
	return out.Bytes()
}

func TestFacesOfACollectionShareTheFileData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fonts.ttc")
	if err := os.WriteFile(path, collection(t, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	loaders, err := opentype.NewLoaders(bytes.NewReader(data))
	if err != nil || len(loaders) != 2 {
		t.Fatalf("collection: %d fonts, %v", len(loaders), err)
	}
	fc := NewFontConfiguration(WithoutSystemFonts())
	var faces []*Face
	for i, ld := range loaders {
		f, err := font.NewFont(ld)
		if err != nil {
			t.Fatal(err)
		}
		faces = append(faces, fc.openSystem(fontscan.Location{File: path, Index: uint16(i)}, font.NewFace(f)))
	}
	if !bytes.Equal(faces[0].Raw, data) || !bytes.Equal(faces[1].Raw, data) {
		t.Fatal("the faces do not hold the collection")
	}
	if &faces[0].Raw[0] != &faces[1].Raw[0] {
		t.Error("each face of a collection reads the file again")
	}
	if faces[0].ID == faces[1].ID {
		t.Error("the faces of a collection have the same ID")
	}
}
