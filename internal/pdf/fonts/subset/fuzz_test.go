package subset

import (
	"os"
	"testing"
)

func FuzzParseAndSubset(f *testing.F) {
	for _, name := range []string{"testfont.otf", "testfont.otb"} {
		data, err := os.ReadFile("../../../../testdata/resources/" + name)
		if err != nil {
			f.Fatalf("read font seed %q: %v", name, err)
		}
		f.Add(data)
	}
	for _, name := range []string{"hinted.otf", "subrs.otf", "cid.otf"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatalf("read font seed %q: %v", name, err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 2<<20 {
			t.Skip()
		}
		font, err := Parse(data, 0)
		if err != nil {
			return
		}
		glyphs := []uint16{0}
		for g := 1; g < font.NumGlyphs() && g < 8; g++ {
			glyphs = append(glyphs, uint16(g))
		}
		font.Subset(glyphs, Options{})
		font.Subset(glyphs, Options{Hinting: true, KeepNotdef: true})
		font.Subset(glyphs, Options{KeepCharStrings: true, KeepNotdef: true})
		font.Subset(glyphs, Options{Blank: true})
		FullBlank(data, 0)
		CIDs(data, 0)
	})
}

func FuzzCIDKeyedCFF(f *testing.F) {
	data, err := os.ReadFile("testdata/cid.otf")
	if err != nil {
		f.Fatal(err)
	}
	tables, _, err := readTables(data, 0)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(tables["CFF "])
	f.Fuzz(func(t *testing.T, table []byte) {
		c, err := parseCIDCFF(table)
		if err != nil {
			return
		}
		glyphs := []uint16{0}
		for g := len(c.charStrings) - 1; g > 0 && len(glyphs) < 8; g-- {
			glyphs = append(glyphs, uint16(g))
		}
		for _, opts := range []Options{{}, {Hinting: true, KeepNotdef: true}, {KeepCharStrings: true, KeepNotdef: true}, {Blank: true}} {
			out, err := c.subset(append(glyphs, 0), opts)
			if err != nil {
				continue
			}
			sub, err := parseCIDCFF(out)
			if err != nil {
				t.Fatalf("%+v: the subset does not parse: %v", opts, err)
			}
			if len(sub.charStrings) != len(glyphs)+1 {
				t.Fatalf("%+v: %d glyphs, want %d", opts, len(sub.charStrings), len(glyphs)+1)
			}
		}
	})
}
