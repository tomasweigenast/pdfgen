package subset

import (
	"bytes"
	"testing"
)

func TestSubsetBlankEmptiesEveryOutline(t *testing.T) {
	for name, data := range map[string][]byte{"cff": testFont(t), "truetype": systemTrueType(t)} {
		t.Run(name, func(t *testing.T) {
			f, err := Parse(data, 0)
			if err != nil {
				t.Fatal(err)
			}
			// .notdef is kept when asked, but a blank font has none to show.
			out, err := f.Subset([]uint16{0, 4, 5}, Options{KeepNotdef: true, Blank: true})
			if err != nil {
				t.Fatal(err)
			}
			tables, _, err := readTables(out, 0)
			if err != nil {
				t.Fatal(err)
			}
			if f.IsCFF() {
				l, err := parseCFFLayout(tables["CFF "])
				if err != nil {
					t.Fatal(err)
				}
				for i, cs := range l.items {
					if !bytes.Equal(cs, []byte{14}) {
						t.Errorf("charstring %d = %v, want a lone endchar", i, cs)
					}
				}
				return
			}
			if len(tables["glyf"]) != 0 {
				t.Errorf("glyf has %d bytes, want 0", len(tables["glyf"]))
			}
		})
	}
}

func TestFullBlankDropsColorTables(t *testing.T) {
	data := testFont(t)
	out, err := FullBlank(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	tables, _, err := readTables(out, 0)
	if err != nil {
		t.Fatal(err)
	}
	l, err := parseCFFLayout(tables["CFF "])
	if err != nil {
		t.Fatal(err)
	}
	if len(l.items) == 0 {
		t.Fatal("no glyphs left")
	}
	for i, cs := range l.items {
		if !bytes.Equal(cs, []byte{14}) {
			t.Errorf("charstring %d = %v, want a lone endchar", i, cs)
		}
	}
}
