package fonts

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts/subset"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

func TestSparseEligibility(t *testing.T) {
	cff, err := os.ReadFile(testutil.ResourcePath(t, "testfont.otf"))
	if err != nil {
		t.Fatal(err)
	}
	cffFace, err := textfonts.NewFace(cff, 0)
	if err != nil {
		t.Fatal(err)
	}
	cffFont := NewRegistry(false).Add(cffFace)
	if cffFont.sparse != nil || cffFont.trySparse || cffFont.identity {
		t.Error("CFF face must use the regular subsetter")
	}
	cffFont.CID(1)
	cffFont.writers = []programWriter{ownWriter{}}
	if _, err := cffFont.fontFile(BuildOptions{}); err != nil || cffFont.parsed == nil {
		t.Errorf("the own subsetter does not parse the CFF face: %v", err)
	}

	variable, err := os.ReadFile("subset/testdata/variable.ttf")
	if err != nil {
		t.Fatal(err)
	}
	variableFace, err := textfonts.NewFace(variable, 0)
	if err != nil {
		t.Fatal(err)
	}
	font := NewRegistry(false).Add(variableFace)
	if font.sparse != nil || font.identity {
		t.Error("variable face must use the regular subsetter")
	}
	font.writers = []programWriter{ownWriter{}}
	if _, err := font.fontFile(BuildOptions{}); err != nil || font.parsed == nil || font.sparse != nil {
		t.Errorf("variable face is not parsed when written: %v", err)
	}
}

func TestStaticTrueTypeEmbedding(t *testing.T) {
	data, err := os.ReadFile(testutil.ResourcePath(t, "caps/testcaps.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	face, err := textfonts.NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := NewRegistry(false).Add(face)
	if !f.trySparse || f.identity {
		t.Fatal("static TrueType face did not select sparse embedding")
	}
	f.writers = []programWriter{ownWriter{}}
	for i, gid := range []uint16{9, 8, 2} {
		if cid := f.CID(gid); int(cid) != i+1 {
			t.Fatalf("glyph %d got CID %d", gid, cid)
		}
	}
	parsed, err := subset.Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	want, err := parsed.Subset([]uint16{0, 9, 8, 2}, subset.Options{Hinting: true})
	if err != nil {
		t.Fatal(err)
	}
	o := BuildOptions{Hinting: true}
	got, err := f.fontFile(o)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("selective font differs from regular subset: %v", err)
	}
	if f.sparse == nil {
		t.Fatal("the sparse subsetter was not opened when the program was written")
	}

	// Force a late failure by supplying an outline source with fewer glyphs.
	short, err := os.ReadFile("subset/testdata/variable-700.ttf")
	if err != nil {
		t.Fatal(err)
	}
	f.sparse = subset.OpenSparse(short, 0)
	if f.sparse == nil {
		t.Fatal("short outline source was declined")
	}
	got, err = f.fontFile(o)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("retry changed the subset or CID order: %v", err)
	}
	f.order = append(f.order, 65535)
	if _, err := f.fontFile(o); err == nil || !strings.Contains(err.Error(), "retrying font subset") {
		t.Fatalf("failed retry returned %v", err)
	}
	f.Face = &textfonts.Face{}
	if _, err := f.fontFile(o); err == nil || !strings.Contains(err.Error(), "retrying font parse") {
		t.Fatalf("failed reparse returned %v", err)
	}

	whole := NewRegistry(true).Add(face)
	if whole.sparse != nil || whole.trySparse || whole.CID(9) != 9 {
		t.Error("whole-font embedding must keep the source glyph indices")
	}
	forms := NewRegistry(false)
	forms.AddForForms(face)
	if font := forms.Add(face); font.sparse != nil || font.trySparse || font.CID(9) != 9 {
		t.Error("form font must be embedded whole")
	}
}
