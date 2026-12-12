package subset

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	gtfont "github.com/tomasweigenast/pdfgen/internal/gotext/font"
	ot "github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// variable.ttf and variable.otf (make_variable.py) are variable fonts with
// the same axes and glyphs, with TrueType and CFF2 outlines.
// variable-instances.json holds their static instances at several points of
// the design space, as written by the fontTools instancer.

type expectedGlyph struct {
	Advance    int        `json:"advance"`
	LSB        int        `json:"lsb"`
	Points     [][3]int   `json:"points"`
	Ends       []int      `json:"ends"`
	Components [][3]int   `json:"components"`
	BBox       []int      `json:"bbox"`
	Path       []pathItem `json:"path"`
}

type pathItem struct {
	Op     string
	Points [][2]float64
}

func (p *pathItem) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil || len(raw) != 2 {
		return fmt.Errorf("bad path item %s", b)
	}
	if err := json.Unmarshal(raw[0], &p.Op); err != nil {
		return err
	}
	return json.Unmarshal(raw[1], &p.Points)
}

type expectedInstance struct {
	Location     map[string]float64 `json:"location"`
	Glyphs       []expectedGlyph    `json:"glyphs"`
	TypoAscender int                `json:"typoAscender"`
	XHeight      int                `json:"xHeight"`
	HheaAscender int                `json:"hheaAscender"`
}

func expectedInstances(t *testing.T) map[string][]expectedInstance {
	t.Helper()
	data, err := os.ReadFile("testdata/variable-instances.json")
	if err != nil {
		t.Fatal(err)
	}
	var out map[string][]expectedInstance
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func readTestFont(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func coordsOf(loc map[string]float64) []Coord {
	var out []Coord
	for _, tag := range []string{"wght", "wdth"} {
		if v, ok := loc[tag]; ok {
			out = append(out, Coord{Tag: tag, Value: v})
		}
	}
	return out
}

var allTestGlyphs = []uint16{0, 1, 2, 3, 4, 5}

// checkTrueTypeInstance compares the glyphs and metrics of an instance with
// the expected ones; glyph i of sfnt is glyph glyphs[i] of the font.
func checkTrueTypeInstance(t *testing.T, sfnt []byte, glyphs []uint16, want expectedInstance) {
	t.Helper()
	tables, _, err := readTables(sfnt, 0)
	if err != nil {
		t.Fatal(err)
	}
	n, err := glyphCountOf(tables)
	if err != nil {
		t.Fatal(err)
	}
	loca, err := readLoca(tables["head"], tables["loca"], n, len(tables["glyf"]))
	if err != nil {
		t.Fatal(err)
	}
	advances, lsbs, err := readHmtx(tables["hhea"], tables["hmtx"], n)
	if err != nil {
		t.Fatal(err)
	}
	for i, src := range glyphs {
		w := want.Glyphs[src]
		if advances[i] != w.Advance || lsbs[i] != w.LSB {
			t.Errorf("glyph %d: advance %d, lsb %d, want %d, %d", src, advances[i], lsbs[i], w.Advance, w.LSB)
		}
		data := tables["glyf"][loca[i]:loca[i+1]]
		g, err := decodeGlyph(data)
		if err != nil {
			t.Fatalf("glyph %d: %v", src, err)
		}
		if len(data) >= 10 {
			var box []int
			for j := 0; j < 4; j++ {
				box = append(box, int(int16(binary.BigEndian.Uint16(data[2+2*j:]))))
			}
			if !reflect.DeepEqual(box, w.BBox) {
				t.Errorf("glyph %d: bounding box %v, want %v", src, box, w.BBox)
			}
		}
		if w.Components != nil {
			var got [][3]int
			for _, c := range g.components {
				gid := c.glyph
				if gid < len(glyphs) {
					gid = int(glyphs[gid])
				}
				got = append(got, [3]int{gid, c.arg1, c.arg2})
			}
			if !reflect.DeepEqual(got, w.Components) {
				t.Errorf("glyph %d: components %v, want %v", src, got, w.Components)
			}
			continue
		}
		var got [][3]int
		for j := range g.x {
			on := 0
			if g.on[j] {
				on = 1
			}
			got = append(got, [3]int{int(g.x[j]), int(g.y[j]), on})
		}
		if !reflect.DeepEqual(got, w.Points) || !reflect.DeepEqual(g.ends, w.Ends) && len(w.Ends) > 0 {
			t.Errorf("glyph %d: points %v ends %v, want %v ends %v", src, got, g.ends, w.Points, w.Ends)
		}
	}
}

func checkNoVariationTables(t *testing.T, sfnt []byte) {
	t.Helper()
	tables, _, err := readTables(sfnt, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range append(varTables, "CFF2") {
		if _, ok := tables[tag]; ok {
			t.Errorf("the instance has a %s table", tag)
		}
	}
}

func TestTrueTypeInstancesHaveTheExpectedOutlines(t *testing.T) {
	data := readTestFont(t, "variable.ttf")
	for _, want := range expectedInstances(t)["ttf"] {
		t.Run(fmt.Sprint(want.Location), func(t *testing.T) {
			f, err := ParseInstance(data, 0, coordsOf(want.Location))
			if err != nil {
				t.Fatal(err)
			}
			out, err := f.Subset(allTestGlyphs, Options{KeepNotdef: true})
			if err != nil {
				t.Fatal(err)
			}
			checkTrueTypeInstance(t, out, allTestGlyphs, want)
			checkNoVariationTables(t, out)

			full, err := FullInstance(data, 0, coordsOf(want.Location))
			if err != nil {
				t.Fatal(err)
			}
			checkTrueTypeInstance(t, full, allTestGlyphs, want)
			checkNoVariationTables(t, full)
			tables, _, _ := readTables(full, 0)
			os2, hhea := tables["OS/2"], tables["hhea"]
			if got := int(int16(binary.BigEndian.Uint16(os2[68:]))); got != want.TypoAscender {
				t.Errorf("OS/2 typo ascender %d, want %d", got, want.TypoAscender)
			}
			if got := int(int16(binary.BigEndian.Uint16(os2[86:]))); got != want.XHeight {
				t.Errorf("OS/2 x-height %d, want %d", got, want.XHeight)
			}
			if got := int(int16(binary.BigEndian.Uint16(hhea[4:]))); got != want.HheaAscender {
				t.Errorf("hhea ascender %d, want %d", got, want.HheaAscender)
			}
		})
	}
}

// checkCFFInstance compares the outlines of the glyphs of an sfnt with CFF
// outlines with the expected ones.
func checkCFFInstance(t *testing.T, sfnt []byte, glyphs []uint16, want expectedInstance) {
	t.Helper()
	if !bytes.HasPrefix(sfnt, []byte("OTTO")) {
		t.Fatal("the instance does not have CFF outlines")
	}
	tables, _, err := readTables(sfnt, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !isCIDKeyed(tables["CFF "]) {
		t.Error("the CFF table is not CID-keyed")
	}
	n, _ := glyphCountOf(tables)
	advances, _, err := readHmtx(tables["hhea"], tables["hmtx"], n)
	if err != nil {
		t.Fatal(err)
	}
	face, err := gtfont.ParseTTF(bytes.NewReader(sfnt))
	if err != nil {
		t.Fatal(err)
	}
	cff, err := parseCIDCFF(tables["CFF "])
	if err != nil {
		t.Fatal(err)
	}
	for i, src := range glyphs {
		w := want.Glyphs[src]
		if advances[i] != w.Advance {
			t.Errorf("glyph %d: advance %d, want %d", src, advances[i], w.Advance)
		}
		if got := charStringWidth(t, cff.charStrings[i]); got != w.Advance {
			t.Errorf("glyph %d: charstring width %d, want %d", src, got, w.Advance)
		}
		o, ok := face.GlyphDataOutline(gtfont.GID(i))
		if !ok {
			t.Fatalf("glyph %d: no outline", src)
		}
		// go-text closes contours with a line back to their start, which
		// fontTools draws as closePath.
		var got []pathItem
		start := 0
		closePath := func() {
			if len(got) == 0 {
				return
			}
			last := got[len(got)-1]
			if last.Op == "lineTo" && last.Points[0] == got[start].Points[0] {
				got = got[:len(got)-1]
			}
			got = append(got, pathItem{Op: "closePath", Points: [][2]float64{}})
		}
		for _, s := range o.Segments {
			p := func(k int) [2]float64 { return [2]float64{float64(s.Args[k].X), float64(s.Args[k].Y)} }
			switch s.Op {
			case ot.SegmentOpMoveTo:
				closePath()
				start = len(got)
				got = append(got, pathItem{"moveTo", [][2]float64{p(0)}})
			case ot.SegmentOpLineTo:
				got = append(got, pathItem{"lineTo", [][2]float64{p(0)}})
			case ot.SegmentOpCubeTo:
				got = append(got, pathItem{"curveTo", [][2]float64{p(0), p(1), p(2)}})
			}
		}
		closePath()
		var wantPath []pathItem
		for _, it := range w.Path {
			if it.Points == nil {
				it.Points = [][2]float64{}
			}
			wantPath = append(wantPath, it)
		}
		if !reflect.DeepEqual(got, wantPath) {
			t.Errorf("glyph %d:\n got %v\nwant %v", src, got, wantPath)
		}
	}
}

func TestCFF2InstancesHaveTheExpectedOutlines(t *testing.T) {
	data := readTestFont(t, "variable.otf")
	for _, want := range expectedInstances(t)["otf"] {
		t.Run(fmt.Sprint(want.Location), func(t *testing.T) {
			f, err := ParseInstance(data, 0, coordsOf(want.Location))
			if err != nil {
				t.Fatal(err)
			}
			out, err := f.Subset(allTestGlyphs, Options{KeepNotdef: true})
			if err != nil {
				t.Fatal(err)
			}
			checkCFFInstance(t, out, allTestGlyphs, want)
			checkNoVariationTables(t, out)

			full, err := FullInstance(data, 0, coordsOf(want.Location))
			if err != nil {
				t.Fatal(err)
			}
			checkCFFInstance(t, full, allTestGlyphs, want)
			checkNoVariationTables(t, full)
		})
	}
}

func TestCFF2PrivateDictIsInstanced(t *testing.T) {
	f, err := ParseInstance(readTestFont(t, "variable.otf"), 0, []Coord{{"wght", 100}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset(allTestGlyphs, Options{Hinting: true})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := cidTable(t, out)
	if len(c.fds) != 1 {
		t.Fatalf("%d Font DICTs, want 1", len(c.fds))
	}
	// BlueValues are delta-encoded: -10 10 500 10 for -10 0 500 510. The
	// first value moves by -5 at the light master, wght 100, which moves
	// them all: -15 -5 495 505. The subroutines are gone.
	var got []string
	for _, e := range c.fds[0].private {
		entries, err := parseCFF2Dict(append(append([]byte(nil), e.operands...), byte(e.op)), nil)
		if e.op >= 1200 || err != nil {
			got = append(got, fmt.Sprint(e.op))
			continue
		}
		got = append(got, fmt.Sprint(e.op, entries[0].args))
	}
	if want := []string{"6 [-15 10 500 10]"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Private DICT %v, want %v", got, want)
	}
}

func TestSubsetOfACompositeInstancesItsComponents(t *testing.T) {
	data := readTestFont(t, "variable.ttf")
	cases := expectedInstances(t)["ttf"]
	want := cases[5] // wght 700
	f, err := ParseInstance(data, 0, coordsOf(want.Location))
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset([]uint16{0, 3}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// The subsetter appends the components a and b after the composite.
	n := numGlyphs(t, out)
	if n != 4 {
		t.Fatalf("%d glyphs, want 4", n)
	}
	want.Glyphs[0] = expectedGlyph{Advance: want.Glyphs[0].Advance, LSB: want.Glyphs[0].LSB}
	checkTrueTypeInstance(t, out, []uint16{0, 3, 1, 2}, expectedInstance{Glyphs: want.Glyphs})
}

func TestInstancesAreReproducible(t *testing.T) {
	for _, name := range []string{"variable.ttf", "variable.otf"} {
		data := readTestFont(t, name)
		coords := []Coord{{"wght", 612.5}, {"wdth", 90}}
		f, err := ParseInstance(data, 0, coords)
		if err != nil {
			t.Fatal(err)
		}
		a, err := f.Subset(allTestGlyphs, Options{})
		if err != nil {
			t.Fatal(err)
		}
		g, _ := ParseInstance(data, 0, coords)
		b, err := g.Subset(allTestGlyphs, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s: two subsets of the same instance differ", name)
		}
	}
}

func TestCoordinatesOutsideTheAxesAreClamped(t *testing.T) {
	data := readTestFont(t, "variable.ttf")
	cases := expectedInstances(t)["ttf"]
	f, err := ParseInstance(data, 0, []Coord{{"wght", 5000}, {"wdth", -3}, {"XXXX", 3}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset(allTestGlyphs, Options{KeepNotdef: true})
	if err != nil {
		t.Fatal(err)
	}
	want := cases[10] // wght 900, wdth 75
	checkTrueTypeInstance(t, out, allTestGlyphs, want)
}

func TestParseReadsVariableFontsAtTheirDefault(t *testing.T) {
	cases := expectedInstances(t)
	f, err := Parse(readTestFont(t, "variable.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset(allTestGlyphs, Options{KeepNotdef: true})
	if err != nil {
		t.Fatal(err)
	}
	checkTrueTypeInstance(t, out, allTestGlyphs, cases["ttf"][0])

	g, err := Parse(readTestFont(t, "variable.otf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err = g.Subset(allTestGlyphs, Options{KeepNotdef: true})
	if err != nil {
		t.Fatal(err)
	}
	checkCFFInstance(t, out, allTestGlyphs, cases["otf"][0])
}

// withTable returns data with the table tag replaced by fn of it.
func withTable(t *testing.T, data []byte, tag string, fn func([]byte) []byte) []byte {
	t.Helper()
	tables, version, err := readTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	tables[tag] = fn(append([]byte(nil), tables[tag]...))
	return writeSFNT(version, tables)
}

func TestBrokenVariationDataIsReported(t *testing.T) {
	ttf := readTestFont(t, "variable.ttf")
	otf := readTestFont(t, "variable.otf")
	for name, data := range map[string][]byte{
		"fvar":      withTable(t, ttf, "fvar", func(b []byte) []byte { return b[:10] }),
		"avar v2":   withTable(t, ttf, "avar", func(b []byte) []byte { b[1] = 2; return b }),
		"gvar":      withTable(t, ttf, "gvar", func(b []byte) []byte { return b[:12] }),
		"MVAR":      withTable(t, ttf, "MVAR", func(b []byte) []byte { return b[:14] }),
		"HVAR":      withTable(t, otf, "HVAR", func(b []byte) []byte { return b[:20] }),
		"VarStore":  withTable(t, otf, "fvar", func(b []byte) []byte { binary.BigEndian.PutUint16(b[8:], 1); return b }),
		"CFF2 blob": withTable(t, otf, "CFF2", func(b []byte) []byte { return b[:8] }),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseInstance(data, 0, []Coord{{"wght", 700}}); !errors.Is(err, ErrVariations) {
				t.Errorf("ParseInstance: error %v, want ErrVariations", err)
			}
			if _, err := FullInstance(data, 0, []Coord{{"wght", 700}}); !errors.Is(err, ErrVariations) {
				t.Errorf("FullInstance: error %v, want ErrVariations", err)
			}
		})
	}
	// Without its variations a TrueType font can still be read.
	broken := withTable(t, ttf, "gvar", func(b []byte) []byte { return b[:12] })
	if _, err := Parse(broken, 0); err != nil {
		t.Errorf("Parse: %v", err)
	}
}

func TestBrokenGlyphVariationsKeepTheDefaultOutline(t *testing.T) {
	data := readTestFont(t, "variable.ttf")
	cases := expectedInstances(t)["ttf"]
	// The first tuple of glyph a claims more data than the glyph has.
	broken := withTable(t, data, "gvar", func(b []byte) []byte {
		g, err := parseGvar(b, make([]axis, 2))
		if err != nil {
			t.Fatal(err)
		}
		binary.BigEndian.PutUint16(b[g.offsets[1]+4:], 0xFFFF)
		return b
	})
	f, err := ParseInstance(broken, 0, []Coord{{"wght", 700}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset(allTestGlyphs, Options{KeepNotdef: true})
	if err != nil {
		t.Fatal(err)
	}
	// Glyph a, outline and phantom points, keeps its default; glyph b is
	// instanced.
	want := cases[5]
	want.Glyphs = append([]expectedGlyph(nil), want.Glyphs...)
	want.Glyphs[1] = cases[0].Glyphs[1]
	checkTrueTypeInstance(t, out, []uint16{0, 1, 2}, want)
}

func TestIUPInfersDeltasLikeTheSpecification(t *testing.T) {
	// One contour of four points; points 0 and 2 are touched.
	x := []float64{0, 100, 200, 300}
	d := []float64{10, 0, 30, 0}
	iupContour(d, []bool{true, false, true, false}, x)
	// Point 1 is between 0 and 2: interpolated. Point 3 is past both:
	// the delta of the nearest, point 2.
	if want := []float64{10, 20, 30, 30}; !reflect.DeepEqual(d, want) {
		t.Errorf("deltas %v, want %v", d, want)
	}
	// Same original coordinates with different deltas give zero.
	d = []float64{5, 0, 7}
	iupContour(d, []bool{true, false, true}, []float64{50, 10, 50})
	if d[1] != 0 {
		t.Errorf("delta %v, want 0", d[1])
	}
	// A single touched point moves the whole contour.
	d = []float64{0, -4, 0}
	iupContour(d, []bool{false, true, false}, []float64{1, 2, 3})
	if want := []float64{-4, -4, -4}; !reflect.DeepEqual(d, want) {
		t.Errorf("deltas %v, want %v", d, want)
	}
}

func TestDeltaWorkIsBounded(t *testing.T) {
	work := maxDeltaWork - 3
	s := tupleStore{axes: []axis{{normalized: 1}}, work: &work}
	// One tuple, peak 1, private "all points", 64 zero deltas per byte.
	headers := []byte{0, 3, 0xA0, 0, 0x40, 0}
	data := []byte{0, 0xBF, 0xBF}
	if err := s.decode(1, headers, data, 128, 1, func(tuple) {}); !errors.Is(err, errDeltaWork) {
		t.Errorf("error %v, want errDeltaWork", err)
	}
}

func TestDictNumbersRoundTrip(t *testing.T) {
	for _, v := range []float64{0, 107, -107, 108, 1131, -1131, 5000, -40000, 1 << 20, 0.039625, -2.25, 1e-5} {
		b := appendDictNumber(nil, v)
		entries, err := parseCFF2Dict(append(b, 6), nil)
		if err != nil || len(entries) != 1 || len(entries[0].args) != 1 {
			t.Fatalf("%v: %v %v", v, entries, err)
		}
		if got := entries[0].args[0]; got != v {
			t.Errorf("%v decodes as %v", v, got)
		}
	}
}

// charString encodes a charstring program of integers and operators (byte
// slices).
func charString(t *testing.T, items ...any) []byte {
	t.Helper()
	var out []byte
	for _, it := range items {
		switch v := it.(type) {
		case int:
			var err error
			if out, err = appendCharStringInt(out, v); err != nil {
				t.Fatal(err)
			}
		case []byte:
			out = append(out, v...)
		}
	}
	return out
}

func convertTestCharString(t *testing.T, cs []byte) []byte {
	t.Helper()
	tab := &cff2Table{charStrings: [][]byte{cs}, fdSelect: []byte{0}, fds: []cff2FontDict{{}}}
	out, err := tab.convertCharString(0)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCFF2StemsBeyondTheCFFStackAreSplit(t *testing.T) {
	var items []any
	for i := 0; i < 30; i++ {
		items = append(items, 20, 10) // stems 20 units apart, 10 wide
	}
	items = append(items, []byte{18}, []byte{19, 0xFF, 0xFF, 0xFF, 0xC0}, 100, 0, []byte{21}, 50, []byte{6})
	out := convertTestCharString(t, charString(t, items...))
	if n := bytes.Count(out, []byte{18}); n < 2 {
		t.Errorf("%d hstemhm operators in %x, want the stems split", n, out)
	}
	if _, err := flattenCharString(out, cffSubrs{}, true); err != nil {
		t.Errorf("the converted charstring is not valid CFF: %v", err)
	}
	// The second operator starts again from zero: its first edge is the
	// absolute edge of the 25th stem.
	at := bytes.IndexByte(out, 18) + 1
	n, v, _ := charStringNumber(out[at:])
	if want := 25*20 + 24*10; v != want || n == 0 {
		t.Errorf("second stem operator starts at %d, want %d", v, want)
	}
}

func TestCFF2PathsAreSimplified(t *testing.T) {
	// A move split in two, a horizontal then vertical line, an empty line,
	// another vertical line, and a curve that is a line.
	cs := charString(t,
		10, 0, []byte{21}, 0, 5, []byte{21},
		40, 60, []byte{6}, 0, 0, []byte{5},
		30, []byte{7},
		0, 0, -100, 0, 0, 0, []byte{8},
	)
	out := convertTestCharString(t, cs)
	want := charString(t, 10, 5, []byte{21}, 40, 0, 0, 90, -100, 0, []byte{5}, []byte{14})
	if !bytes.Equal(out, want) {
		t.Errorf("charstring %x, want %x", out, want)
	}
}

func TestMalformedCFF2GlyphsAreEmpty(t *testing.T) {
	tab := &cff2Table{
		charStrings: [][]byte{{14}, charString(t, 1, 2, 3, []byte{21})},
		fdSelect:    []byte{0, 0},
		fds:         []cff2FontDict{{}},
	}
	c, err := tab.toCID([]uint16{0, 1}, false, []int{500, 600})
	if err != nil {
		t.Fatal(err)
	}
	if want := charString(t, 600, []byte{14}); !bytes.Equal(c.charStrings[1], want) {
		t.Errorf("glyph 1 is %x, want an empty glyph %x", c.charStrings[1], want)
	}
}

// charStringWidth returns the width a flattened charstring gives its glyph,
// against a nominal and default width of 0.
func charStringWidth(t *testing.T, cs []byte) int {
	t.Helper()
	var args []int
	for i := 0; i < len(cs); {
		if n, v, ok := charStringNumber(cs[i:]); ok {
			args = append(args, v)
			i += n
			continue
		}
		odd := len(args)%2 == 1
		switch cs[i] {
		case 4, 22: // vmoveto, hmoveto
			odd = len(args) == 2
		case 14: // endchar
			odd = len(args) == 1 || len(args) == 5
		}
		if odd {
			return args[0]
		}
		return 0
	}
	t.Fatal("charstring without operators")
	return 0
}

func TestTuplesWithoutPointsMoveNothing(t *testing.T) {
	work := 0
	s := tupleStore{axes: []axis{{normalized: 1}}, work: &work}
	// One tuple, peak 1, neither shared nor private point numbers.
	headers := []byte{0, 1, 0x80, 0, 0x40, 0}
	data := []byte{0}
	dx, dy := make([]float64, 6), make([]float64, 6)
	orig := make([]float64, 6)
	calls := 0
	err := s.decode(1, headers, data, 6, 2, func(tp tuple) {
		calls++
		addDeltas(dx, dy, tp, orig, orig, []int{1})
	})
	if err != nil || calls != 1 {
		t.Fatalf("%d tuples, error %v", calls, err)
	}
	for i := range dx {
		if dx[i] != 0 || dy[i] != 0 {
			t.Errorf("point %d moved by (%v, %v)", i, dx[i], dy[i])
		}
	}
}

func TestPointNumbersOutsideTheGlyphAreRejected(t *testing.T) {
	if _, _, _, err := readPackedPoints([]byte{2, 1, 0, 7}, 4); err == nil {
		t.Error("point 7 of a glyph of 4 points was read")
	}
}

func TestCompositesThatUseThemselvesHaveNoBox(t *testing.T) {
	self := glyfGlyph{contours: -1}
	for range 6 {
		self.components = append(self.components, component{glyph: 5})
	}
	in := &glyfInstance{
		bbox: map[int][4]int{}, empty: map[int]bool{},
		decoded: map[int]*glyfGlyph{5: &self},
	}
	done := make(chan bool)
	go func() {
		_, ok := in.glyphBBox(5, 0)
		done <- ok
	}()
	select {
	case ok := <-done:
		if ok {
			t.Error("a composite made of itself has a box")
		}
	case <-time.After(timeLimit(10 * time.Second)):
		t.Fatal("measuring a composite made of itself does not end")
	}
}

func TestBrokenCFF2TablesAreRejected(t *testing.T) {
	// A CFF2 header and a Top DICT of 9 bytes: CharStrings, FDArray.
	table := func(charStrings []byte) []byte {
		top := append(append([]byte(nil), charStrings...), 17)
		top = append(top, 28, 0, 30, 12, 36)
		b := []byte{2, 0, 5, 0, byte(len(top))}
		b = append(b, top...)
		return append(b, 0, 0, 0, 0) // empty global subroutines
	}
	cases := map[string][]byte{
		// A real operand of 1E300 as the CharStrings offset.
		"huge offset": table([]byte{30, 0x1B, 0x30, 0x0F}),
		// An INDEX of one item whose last offset is past the table.
		"truncated INDEX": append(table([]byte{28, 0, 18}), 0, 0, 0, 1, 1, 1),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseCFF2(b, nil); err == nil {
				t.Error("the table was read")
			}
		})
	}
}

func TestItemStoresSharingTheirDataAreBounded(t *testing.T) {
	// A region list of one region, and 64 data offsets to the same item
	// variation data of 65535 region references.
	const n = 64
	regionsAt := 8 + 4*n
	dataAt := regionsAt + 4 + 6
	b := []byte{0, 1}
	b = binary.BigEndian.AppendUint32(b, uint32(regionsAt))
	b = binary.BigEndian.AppendUint16(b, n)
	for range n {
		b = binary.BigEndian.AppendUint32(b, uint32(dataAt))
	}
	b = append(b, 0, 1, 0, 1, 0, 0, 0x40, 0, 0x40, 0)
	b = append(b, 0, 0, 0, 0, 0xFF, 0xFF)
	b = append(b, make([]byte, 2*0xFFFF)...)
	if _, err := parseItemStore(b, []axis{{normalized: 1}}); err == nil {
		t.Error("the store was read")
	}
}
