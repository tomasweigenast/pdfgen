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
	for _, name := range []string{"hinted.otf", "subrs.otf"} {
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
	})
}
