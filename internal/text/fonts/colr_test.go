package fonts

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The documents in testdata/colr are the expected images of each glyph of
// the COLR test fonts, in font units. An empty file stands for a glyph that
// has no image: an empty or unbounded glyph.
func TestGlyphCOLRDocuments(t *testing.T) {
	for _, tc := range []struct {
		font, prefix string
		glyphs       int
	}{
		{"testemoji-colr.ttf", "colr", 18},
		{"testemoji-colr-loops.ttf", "loops", 6},
	} {
		face, err := NewFace(readResource(t, tc.font), 0)
		if err != nil {
			t.Fatal(err)
		}
		for gid := range tc.glyphs {
			t.Run(fmt.Sprintf("%s-%d", tc.prefix, gid), func(t *testing.T) {
				want, err := os.ReadFile(filepath.Join("testdata", "colr", fmt.Sprintf("%s-%d.svg", tc.prefix, gid)))
				if err != nil {
					t.Fatal(err)
				}
				got, ok := face.GlyphCOLR(uint16(gid))
				if ok != (len(want) > 0) {
					t.Fatalf("GlyphCOLR(%d) ok = %v, want %v", gid, ok, len(want) > 0)
				}
				if !sameDocument(string(got), string(want)) {
					t.Errorf("GlyphCOLR(%d) =\n%s\nwant\n%s", gid, got, want)
				}
			})
		}
	}
}

var number = regexp.MustCompile(`-?[0-9]+(\.[0-9]+)?`)

// sameDocument reports whether two documents are the same, but for numbers
// that differ in their last written decimal: the sines and cosines of sweep
// gradients may round either way.
func sameDocument(a, b string) bool {
	if number.ReplaceAllString(a, "#") != number.ReplaceAllString(b, "#") {
		return false
	}
	na, nb := number.FindAllString(a, -1), number.FindAllString(b, -1)
	for i := range na {
		x, _ := strconv.ParseFloat(na[i], 64)
		y, _ := strconv.ParseFloat(nb[i], 64)
		if math.Abs(x-y) > 0.0101 {
			return false
		}
	}
	return true
}

func TestColorTablesCOLR(t *testing.T) {
	face, err := NewFace(readResource(t, "testemoji-colr.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := face.Color(); got != (ColorTables{COLR: true}) {
		t.Errorf("Color() = %+v", got)
	}
	plain, err := NewFace(readResource(t, "testemoji-svg.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := plain.GlyphCOLR(1); ok {
		t.Error("a face without COLR table has COLR documents")
	}
}

// A paint graph that fans out to every glyph of a long chain twice is cut
// by the limits on the paints visited, in a bounded time and size.
func TestGlyphCOLRFanOutIsBounded(t *testing.T) {
	face, err := NewFace(readResource(t, "testemoji-colr-loops.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for gid := range uint16(47) {
		doc, _ := face.GlyphCOLR(gid)
		if len(doc) > colrMaxDocument {
			t.Errorf("glyph %d has a document of %d bytes", gid, len(doc))
		}
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("painting the glyphs took %v", d)
	}
}

// Documents never grow past the size limit, whatever the paint graph.
func TestGlyphCOLRDocumentLimit(t *testing.T) {
	var s colrSVG
	s.init()
	chunk := strings.Repeat("x", 1<<16)
	for range 2 * colrMaxDocument / len(chunk) {
		s.write(s.body(), chunk)
	}
	if !s.overflowed || s.size > colrMaxDocument {
		t.Errorf("size %d, overflowed %v", s.size, s.overflowed)
	}
}
