package fonts

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/text/fontfile"
)

// parsedFontOf loads the installed font at path and returns its parsed font,
// the outlines of its first glyphs and the file it was read from. The face
// and its configuration are unreachable once it returns.
func parsedFontOf(t *testing.T, path string) (*font.Font, []font.GlyphData, *fontfile.File) {
	t.Helper()
	face := faceAt(NewFontConfiguration(WithoutSystemFonts()), path, 0)
	if face == nil {
		t.Fatal("the installed face was not loaded")
	}
	file, err := fontfile.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	file.Release()
	if &face.Raw[0] != &file.Bytes()[0] {
		t.Fatal("the face does not read the shared file")
	}
	gt := face.GoText.Font
	outlines := glyphOutlines(gt)
	return gt, outlines, file
}

func glyphOutlines(gt *font.Font) []font.GlyphData {
	face := font.NewFace(gt)
	var out []font.GlyphData
	for gid := range font.GID(16) {
		out = append(out, face.GlyphData(gid))
	}
	return out
}

// The outline tables of a parsed font are views of the mapped file, so the
// parsed font, which the shaper and the font scanner can hold on its own,
// keeps the file mapped after its face and configuration are collected, and
// lets it go once it is collected itself.
func TestParsedFontKeepsMappedOutlinesAlive(t *testing.T) {
	for _, name := range []string{"caps/testcaps.ttf", "testfont.otf"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), filepath.Base(name))
			if err := os.WriteFile(path, readResource(t, name), 0o600); err != nil {
				t.Fatal(err)
			}
			gt, want, file := parsedFontOf(t, path)

			for range 5 {
				runtime.GC()
			}
			opened, err := fontfile.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			opened.Release()
			if opened != file {
				t.Fatal("the file was released while its parsed font was reachable")
			}
			if got := glyphOutlines(gt); !reflect.DeepEqual(got, want) {
				t.Fatal("the outlines changed after the face was collected")
			}
			runtime.KeepAlive(gt)

			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				runtime.GC()
				opened, err := fontfile.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				opened.Release()
				if opened != file {
					return
				}
				time.Sleep(time.Millisecond)
			}
			t.Fatal("the file was retained after its parsed font was collected")
		})
	}
}
