//go:build darwin || linux

package fonts

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/text/fontfile"
)

// Loading an installed font, shaping with it and reading a few outlines
// read only the outlines of the glyphs used: the rest of the mapped 'glyf'
// table is made unreadable before the face is loaded, so reading it would
// crash the test.
func TestInstalledFaceReadsOnlyTheOutlinesItUses(t *testing.T) {
	const count = 4000
	glyphs := make([][]byte, count)
	for i := 1; i < count; i++ {
		glyphs[i] = triangle
	}
	path := filepath.Join(t.TempDir(), "many.ttf")
	data := glyfFont(glyphs)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	fontfile.MapWritableFilesForTest(t)
	file, err := fontfile.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Release()
	if !file.Mapped() {
		t.Skip("the font file is not mapped")
	}
	mapped := file.Bytes()
	off, length := sfntTableRange(t, mapped, "glyf")
	page := os.Getpagesize()
	// Keep the first glyphs readable: they fill the page that holds the
	// start of the table and the next one.
	from := (off/page + 2) * page
	to := (off + length) / page * page
	if to-from < 2*page {
		t.Fatalf("glyf spans %d bytes, too few pages to protect", length)
	}
	protected := mapped[from:to:to]
	if err := syscall.Mprotect(protected, syscall.PROT_NONE); err != nil {
		t.Skipf("mprotect: %v", err)
	}
	defer func() {
		if err := syscall.Mprotect(protected, syscall.PROT_READ); err != nil {
			t.Fatal(err)
		}
	}()

	face := faceAt(NewFontConfiguration(WithoutSystemFonts()), path, 0)
	if face == nil {
		t.Fatal("the installed face was not loaded")
	}
	if &face.Raw[0] != &mapped[0] {
		t.Fatal("the face does not read the protected mapping")
	}
	if w := textWidth(t, face, 16, "AAA"); w < 0 {
		t.Fatalf("width %v", w)
	}
	gt := font.NewFace(face.GoText.Font)
	for gid := range font.GID(8) {
		if _, ok := gt.GlyphData(gid).(font.GlyphOutline); !ok {
			t.Fatalf("glyph %d has no outline", gid)
		}
	}
}
