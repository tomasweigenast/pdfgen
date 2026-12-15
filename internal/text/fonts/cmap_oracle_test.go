package fonts

import (
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// oracleCmap is a straightforward decoder of the Unicode cmap subtables of
// formats 4 and 12, written from the font specification and sharing no code
// with the library decoders. It expands the subtable into a map.
type oracleCmap struct {
	glyphs map[rune]uint16
}

// oracleSubtable picks the Unicode subtable the way the library does for the
// fonts that have no symbol or Mac-only encoding: full repertoire first, then
// the Basic Multilingual Plane ones.
var oracleOrder = [][2]uint16{{3, 10}, {0, 6}, {0, 4}, {3, 1}, {0, 3}, {0, 2}, {0, 1}, {0, 0}}

func decodeOracleCmap(table []byte) (*oracleCmap, string) {
	be := binary.BigEndian
	if len(table) < 4 {
		return nil, "short cmap"
	}
	n := int(be.Uint16(table[2:]))
	offsets := map[[2]uint16]uint32{}
	for i := range n {
		rec := table[4+8*i:]
		id := [2]uint16{be.Uint16(rec), be.Uint16(rec[2:])}
		if _, dup := offsets[id]; !dup {
			offsets[id] = be.Uint32(rec[4:])
		}
	}
	if _, symbol := offsets[[2]uint16{3, 0}]; symbol {
		return nil, "symbol cmap"
	}
	for _, id := range oracleOrder {
		off, ok := offsets[id]
		if !ok {
			continue
		}
		sub := table[off:]
		switch format := be.Uint16(sub); format {
		case 4:
			return decodeFormat4(sub), ""
		case 12:
			return decodeFormat12(sub), ""
		default:
			return nil, fmt.Sprintf("unsupported format %d", format)
		}
	}
	return nil, "no Unicode subtable"
}

func decodeFormat4(sub []byte) *oracleCmap {
	be := binary.BigEndian
	segX2 := int(be.Uint16(sub[6:]))
	seg := segX2 / 2
	endCodes := sub[14:]
	startCodes := sub[16+segX2:]
	deltas := sub[16+2*segX2:]
	rangeOffsets := sub[16+3*segX2:]
	c := &oracleCmap{glyphs: map[rune]uint16{}}
	for i := range seg {
		end := be.Uint16(endCodes[2*i:])
		start := be.Uint16(startCodes[2*i:])
		delta := be.Uint16(deltas[2*i:])
		ro := be.Uint16(rangeOffsets[2*i:])
		for code := int(start); code <= int(end) && start <= end; code++ {
			if code == 0xFFFF {
				break
			}
			var gid uint16
			if ro == 0 {
				gid = uint16(code) + delta
			} else {
				// The offset is relative to the range offset word itself.
				pos := 16 + 3*segX2 + 2*i + int(ro) + 2*(code-int(start))
				if pos+2 > len(sub) {
					continue
				}
				gid = be.Uint16(sub[pos:])
				if gid != 0 {
					gid += delta
				}
			}
			if gid != 0 {
				c.glyphs[rune(code)] = gid
			}
		}
	}
	return c
}

func decodeFormat12(sub []byte) *oracleCmap {
	be := binary.BigEndian
	groups := int(be.Uint32(sub[12:]))
	c := &oracleCmap{glyphs: map[rune]uint16{}}
	for i := range groups {
		g := sub[16+12*i:]
		start, end, gid := be.Uint32(g), be.Uint32(g[4:]), be.Uint32(g[8:])
		for code := start; code <= end && code <= 0x10FFFF; code++ {
			if id := gid + (code - start); id != 0 && id <= 0xFFFF {
				c.glyphs[rune(code)] = uint16(id)
			}
		}
	}
	return c
}

// repoFonts lists the font files kept in the repository's test data.
func repoFonts(t *testing.T) []string {
	t.Helper()
	root := testutil.ModuleRoot(t)
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".plan", "node_modules", "dist":
				return fs.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".ttf", ".otf", ".ttc", ".otb", ".woff", ".woff2":
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("no fonts found")
	}
	return out
}

// TestNominalGlyphMatchesIndependentCmapDecoder compares the face's cmap
// lookup with a separate format 4 and 12 decoder for every code point of
// Unicode, in every face of every font file of the repository, including
// WOFF, bitmap-only and collection files.
func TestNominalGlyphMatchesIndependentCmapDecoder(t *testing.T) {
	root := testutil.ModuleRoot(t)
	compared := 0
	for _, path := range repoFonts(t) {
		rel, _ := filepath.Rel(root, path)
		t.Run(filepath.ToSlash(rel), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// Every face of a collection.
			for index := 0; ; index++ {
				face, err := NewFace(data, index)
				if err != nil {
					if index == 0 {
						t.Skipf("not loadable: %v", err)
					}
					break
				}
				t.Run(fmt.Sprintf("face%d", index), func(t *testing.T) {
					oracle, why := decodeOracleCmap(fontTable(t, face, "cmap"))
					if oracle == nil {
						t.Skipf("oracle does not cover this font: %s", why)
					}
					// All code points, the supplementary planes included.
					for r := rune(0); r <= 0x10FFFF; r++ {
						want, found := oracle.glyphs[r]
						got, ok := face.GoText.NominalGlyph(r)
						if uint16(got) != want || ok != found {
							t.Errorf("%U: glyph %d, present %t; want %d, present %t", r, got, ok, want, found)
						}
					}
					compared++
					t.Logf("%d mapped code points", len(oracle.glyphs))
				})
			}
		})
	}
	if compared == 0 {
		t.Fatal("no font was compared")
	}
}
