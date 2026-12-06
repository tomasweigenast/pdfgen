package fonts

import (
	"bytes"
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
// gradients may round either way, and fused multiply-adds on some
// architectures move the float32 control points of large wedges by a few
// hundredths of a unit.
func sameDocument(a, b string) bool {
	if number.ReplaceAllString(a, "#") != number.ReplaceAllString(b, "#") {
		return false
	}
	na, nb := number.FindAllString(a, -1), number.FindAllString(b, -1)
	for i := range na {
		x, _ := strconv.ParseFloat(na[i], 64)
		y, _ := strconv.ParseFloat(nb[i], 64)
		if math.Abs(x-y) > 0.05 {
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

// loadWithin loads a face, failing the test when loading takes longer than
// limit.
func loadWithin(t *testing.T, name string, limit time.Duration) *Face {
	t.Helper()
	data := readResource(t, name)
	type result struct {
		face *Face
		err  error
	}
	done := make(chan result, 1)
	go func() {
		face, err := NewFace(data, 0)
		done <- result{face, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		if !bytes.Equal(r.face.Raw, data) {
			t.Errorf("%s: Raw is not the font data", name)
		}
		return r.face
	case <-time.After(limit):
		t.Fatalf("loading %s took more than %v", name, limit)
		return nil
	}
}

// A COLR table that nests paints too deeply, or shares them so much that
// expanding them would never end, is dropped as a whole, as HarfBuzz does:
// the font loads quickly and its glyphs are drawn as plain outlines.
func TestCOLRTableOverLimitsIsIgnored(t *testing.T) {
	for _, name := range []string{"colr-shared-paints.ttf", "colr-deep-paints.ttf"} {
		t.Run(name, func(t *testing.T) {
			face := loadWithin(t, name, time.Second)
			if got := face.Color(); got.Any() {
				t.Errorf("Color() = %+v, want no color tables", got)
			}
			if face.GoText.COLR != nil {
				t.Error("the COLR table was parsed")
			}
			if _, ok := face.GlyphCOLR(1); ok {
				t.Error("glyph 1 has a COLR document")
			}
			if !face.HasGlyph('A') {
				t.Error("the font lost its cmap")
			}
		})
	}
}

func TestCOLRSaneRejectsOutOfRangePaints(t *testing.T) {
	// A version 1 header, then a base glyph list with one paint at offset
	// 10, past the end of the table.
	table := make([]byte, 34)
	table[1] = 1
	table[17] = 34
	table = append(table, 0, 0, 0, 1, 0, 1, 0, 0, 0, 10)
	if colrSane(table) {
		t.Error("a paint out of the table is accepted")
	}
	table = append(table, 2, 0, 0, 0x40, 0)
	if !colrSane(table) {
		t.Error("a solid paint is rejected")
	}
}

// Only the directory of the given face of a collection loses the table.
func TestWithoutTableInCollection(t *testing.T) {
	font := readResource(t, "colr-deep-paints.ttf")
	const dir = 20
	ttc := append([]byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x02\x00\x00\x00\x00\x00\x00\x00\x14"), font...)
	out := withoutTable(ttc, 1, "COLR")
	listed := func(data []byte) bool {
		n := int(data[dir+5])
		return bytes.Contains(data[dir+12:dir+12+16*n], []byte("COLR"))
	}
	if listed(out) {
		t.Error("the COLR table is still listed")
	}
	if !listed(ttc) {
		t.Error("the font data was changed")
	}
	if !bytes.Equal(withoutTable(ttc, 0, "COLR"), ttc) {
		t.Error("the directory of face 0 was changed")
	}
}

// Paint graphs right at the limits keep their color glyphs.
func TestCOLRTableAtLimitsIsKept(t *testing.T) {
	for _, name := range []string{"colr-shared-paints-budget.ttf", "colr-deep-paints-limit.ttf"} {
		t.Run(name, func(t *testing.T) {
			face := loadWithin(t, name, time.Second)
			if got := face.Color(); got != (ColorTables{COLR: true}) {
				t.Errorf("Color() = %+v", got)
			}
			if _, ok := face.GlyphCOLR(1); !ok {
				t.Error("glyph 1 has no COLR document")
			}
		})
	}
}
