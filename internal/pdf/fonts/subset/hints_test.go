package subset

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// hintedFont reads a CFF font whose glyphs a to e (glyphs 1 to 5)
// declare stem hints and masks and draw through local and global
// subroutines.
func hintedFont(t *testing.T, name string) *Font {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// cffGlyphPrograms returns the charstrings of the CFF table of an sfnt as
// text, with the number of global subroutines and whether the Private DICT
// declares local ones.
func cffGlyphPrograms(t *testing.T, sfnt []byte) (programs []string, gsubrs int, localSubrs bool) {
	t.Helper()
	tables, _, err := readTables(sfnt, 0)
	if err != nil {
		t.Fatal(err)
	}
	table := tables["CFF "]
	l, err := parseCFFLayout(table)
	if err != nil {
		t.Fatal(err)
	}
	_, off, _ := cffIndex(table, int(table[2]))
	_, off, _ = cffIndex(table, off)
	_, off, _ = cffIndex(table, off)
	g, _, err := cffIndex(table, off)
	if err != nil {
		t.Fatal(err)
	}
	if l.private >= 0 {
		for _, e := range l.top {
			if e.op == cffOpPrivate {
				entries, err := parseDict(table[l.private : l.private+e.values[0]])
				if err != nil {
					t.Fatal(err)
				}
				for _, p := range entries {
					localSubrs = localSubrs || p.op == cffOpSubrs
				}
			}
		}
	}
	for _, cs := range l.items {
		programs = append(programs, charStringText(t, cs))
	}
	return programs, len(g), localSubrs
}

// charStringText decodes a charstring without subroutine calls, counting
// stems to find the length of masks.
func charStringText(t *testing.T, cs []byte) string {
	t.Helper()
	names := map[int]string{
		1: "hstem", 3: "vstem", 4: "vmoveto", 5: "rlineto", 6: "hlineto",
		7: "vlineto", 8: "rrcurveto", 10: "callsubr", 11: "return",
		14: "endchar", 18: "hstemhm", 19: "hintmask", 20: "cntrmask",
		21: "rmoveto", 22: "hmoveto", 23: "vstemhm", 29: "callgsubr",
	}
	var words []string
	args, stems := 0, 0
	for i := 0; i < len(cs); {
		b0 := int(cs[i])
		switch {
		case b0 == 28:
			words = append(words, fmt.Sprint(int16(binary.BigEndian.Uint16(cs[i+1:]))))
			i += 3
			args++
		case b0 >= 32 && b0 <= 246:
			words = append(words, fmt.Sprint(b0-139))
			i++
			args++
		case b0 >= 247 && b0 <= 250:
			words = append(words, fmt.Sprint((b0-247)*256+int(cs[i+1])+108))
			i += 2
			args++
		case b0 >= 251 && b0 <= 254:
			words = append(words, fmt.Sprint(-(b0-251)*256-int(cs[i+1])-108))
			i += 2
			args++
		case b0 == 255:
			words = append(words, fmt.Sprintf("%.2f", float64(int32(binary.BigEndian.Uint32(cs[i+1:])))/65536))
			i += 5
			args++
		case b0 == 12:
			words = append(words, fmt.Sprintf("op12.%d", cs[i+1]))
			i += 2
			args = 0
		default:
			name, ok := names[b0]
			if !ok {
				name = fmt.Sprintf("op%d", b0)
			}
			words = append(words, name)
			i++
			switch b0 {
			case 1, 3, 18, 23:
				stems += args / 2
			case 19, 20:
				stems += args / 2
				n := (stems + 7) / 8
				words = append(words, fmt.Sprintf("%x", cs[i:i+n]))
				i += n
			}
			args = 0
		}
	}
	return strings.Join(words, " ")
}

var hintedPrograms = []string{
	"endchar",
	"600 100 50 300 50 hstemhm 100 400 hintmask e0 100 100 rmoveto 400 0 rlineto 0 400 rlineto -400 0 rlineto endchar",
	"600 10 20 hstem 30 40 vstem cntrmask c0 100 100 rmoveto 400 0 rlineto 0 400 rlineto -400 0 rlineto 150 0 rmoveto 0 300 rlineto 100 0 rlineto 0 -300 rlineto endchar",
	"600 100 50 vstem 100 100 rmoveto 300 0 rlineto 0 300 rlineto endchar",
	"600 100 50 300 50 hstemhm hintmask 80 100 100 rmoveto 400 0 rlineto 0 400 rlineto -400 0 rlineto hintmask 40 150 0 rmoveto 0 300 rlineto 100 0 rlineto 0 -300 rlineto endchar",
	"600 0 0 rmoveto 0 20 rlineto endchar",
}

var unhintedPrograms = []string{
	"endchar",
	"600 100 100 rmoveto 400 0 rlineto 0 400 rlineto -400 0 rlineto endchar",
	"600 100 100 rmoveto 400 0 rlineto 0 400 rlineto -400 0 rlineto 150 0 rmoveto 0 300 rlineto 100 0 rlineto 0 -300 rlineto endchar",
	"600 100 100 rmoveto 300 0 rlineto 0 300 rlineto endchar",
	"600 100 100 rmoveto 400 0 rlineto 0 400 rlineto -400 0 rlineto 150 0 rmoveto 0 300 rlineto 100 0 rlineto 0 -300 rlineto endchar",
	"600 0 0 rmoveto 0 20 rlineto endchar",
}

func TestNoHintingDropsCFFHints(t *testing.T) {
	f := hintedFont(t, "hinted.otf")
	for _, tc := range []struct {
		hinting bool
		want    []string
	}{{false, unhintedPrograms}, {true, hintedPrograms}} {
		t.Run(fmt.Sprintf("hinting=%v", tc.hinting), func(t *testing.T) {
			out, err := f.Subset([]uint16{0, 1, 2, 3, 4, 5}, Options{Hinting: tc.hinting})
			if err != nil {
				t.Fatal(err)
			}
			programs, gsubrs, localSubrs := cffGlyphPrograms(t, out)
			if gsubrs != 0 || localSubrs {
				t.Errorf("subset keeps subroutines: %d global, local %v", gsubrs, localSubrs)
			}
			if len(programs) != len(tc.want) {
				t.Fatalf("%d glyphs, want %d", len(programs), len(tc.want))
			}
			for i, p := range programs {
				if p != tc.want[i] {
					t.Errorf("glyph %d:\n got %s\nwant %s", i, p, tc.want[i])
				}
			}
		})
	}
}

func TestSubsetKeepsCFFNotdefWithoutHints(t *testing.T) {
	f := hintedFont(t, "hinted.otf")
	out, err := f.Subset([]uint16{0, 4, 0}, Options{KeepNotdef: true})
	if err != nil {
		t.Fatal(err)
	}
	programs, _, _ := cffGlyphPrograms(t, out)
	want := []string{"500 endchar", unhintedPrograms[4], "500 endchar"}
	if strings.Join(programs, "\n") != strings.Join(want, "\n") {
		t.Errorf("programs:\n%s\nwant\n%s", strings.Join(programs, "\n"), strings.Join(want, "\n"))
	}
}

func TestSubroutineDepthIsBounded(t *testing.T) {
	f := hintedFont(t, "subrs.otf")
	for glyph, name := range []string{"recursive", "deep", "fan-out"} {
		t.Run(name, func(t *testing.T) {
			for _, hinting := range []bool{false, true} {
				start := time.Now()
				_, err := f.Subset([]uint16{0, uint16(glyph + 1)}, Options{Hinting: hinting})
				if !errors.Is(err, ErrCharStrings) {
					t.Errorf("hinting=%v: error %v, want ErrCharStrings", hinting, err)
				}
				if d := time.Since(start); d > timeLimit(2*time.Second) {
					t.Errorf("hinting=%v: took %v", hinting, d)
				}
			}
		})
	}
}

func TestFlattenedSubsetSizeIsBounded(t *testing.T) {
	f := hintedFont(t, "subrs.otf")
	// Glyph 4 flattens to about 21 KB, within the limits of one glyph.
	if _, err := f.Subset([]uint16{0, 4}, Options{}); err != nil {
		t.Fatalf("one large glyph: %v", err)
	}
	glyphs := make([]uint16, 2000)
	for i := range glyphs {
		glyphs[i] = 4
	}
	start := time.Now()
	if _, err := flattenCFF(f.sfnt.Tables["CFF "], glyphs, false); !errors.Is(err, ErrCharStrings) {
		t.Errorf("2000 large glyphs: error %v, want ErrCharStrings", err)
	}
	if d := time.Since(start); d > timeLimit(2*time.Second) {
		t.Errorf("took %v", d)
	}
}

func TestFlattenedSubsetOperationsAreBounded(t *testing.T) {
	f := hintedFont(t, "subrs.otf")
	// Glyph 7 runs about 14000 operations and draws nothing.
	glyphs := make([]uint16, 1300)
	for i := range glyphs {
		glyphs[i] = 7
	}
	start := time.Now()
	if _, err := flattenCFF(f.sfnt.Tables["CFF "], glyphs, false); !errors.Is(err, ErrCharStrings) {
		t.Errorf("error %v, want ErrCharStrings", err)
	}
	if d := time.Since(start); d > timeLimit(5*time.Second) {
		t.Errorf("took %v", d)
	}
	if _, err := flattenCFF(f.sfnt.Tables["CFF "], glyphs[:100], false); err != nil {
		t.Errorf("100 glyphs: %v", err)
	}
}
