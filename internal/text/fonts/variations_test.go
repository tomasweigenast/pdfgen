package fonts

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
	"github.com/tomasweigenast/pdfgen/internal/gotext/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

var (
	wghtTag = opentype.MustNewTag("wght")
	opszTag = opentype.MustNewTag("opsz")
)

func TestVariationsForFontStyle(t *testing.T) {
	ital := Axis{Tag: italTag, Min: 0, Default: 0, Max: 1}
	slnt := Axis{Tag: slntTag, Min: -12, Default: 0, Max: 0}
	backwards := Axis{Tag: slntTag, Min: 0, Default: 0, Max: 15}
	settings := func(items ...props.FontSetting) props.FontSettings { return props.FontSettings{Items: items} }
	normal := props.FontSettings{Normal: true}

	tests := []struct {
		name     string
		axes     []Axis
		style    string
		settings props.FontSettings
		want     []font.Variation
	}{
		{"normal leaves ital", []Axis{ital}, "normal", normal, nil},
		{"empty style is normal", []Axis{ital}, "", normal, nil},
		{"italic sets ital", []Axis{ital}, "italic", normal, []font.Variation{{Tag: italTag, Value: 1}}},
		{"oblique sets ital without slnt", []Axis{ital}, "oblique", normal, []font.Variation{{Tag: italTag, Value: 1}}},
		{"normal leaves slnt", []Axis{slnt}, "normal", normal, nil},
		{"oblique slants to the minimum", []Axis{slnt}, "oblique", normal, []font.Variation{{Tag: slntTag, Value: -12}}},
		{"italic slants without ital", []Axis{slnt}, "italic", normal, []font.Variation{{Tag: slntTag, Value: -12}}},
		{"oblique slants to a non-zero maximum", []Axis{backwards}, "oblique", normal, []font.Variation{{Tag: slntTag, Value: 15}}},
		{"italic prefers ital", []Axis{slnt, ital}, "italic", normal, []font.Variation{{Tag: italTag, Value: 1}}},
		{"oblique prefers slnt", []Axis{ital, slnt}, "oblique", normal, []font.Variation{{Tag: slntTag, Value: -12}}},
		{"settings win over italic", []Axis{ital}, "italic", settings(props.FontSetting{Tag: "ital", Value: 0}),
			[]font.Variation{{Tag: italTag, Value: 0}}},
		{"settings win over oblique", []Axis{slnt}, "oblique", settings(props.FontSetting{Tag: "slnt", Value: -6}),
			[]font.Variation{{Tag: slntTag, Value: -6}}},
		{"settings apply to normal", []Axis{ital}, "normal", settings(props.FontSetting{Tag: "ital", Value: 1}),
			[]font.Variation{{Tag: italTag, Value: 1}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := staticVariableFace(tc.axes...).VariationsFor(400, tc.style, 16, tc.settings)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestVariationsForKeepsWeightAndSizeWithStyle(t *testing.T) {
	f := staticVariableFace(
		Axis{Tag: wghtTag, Min: 400, Default: 400, Max: 700},
		Axis{Tag: slntTag, Min: -12, Default: 0, Max: 0},
		Axis{Tag: opszTag, Min: 8, Default: 14, Max: 32},
	)
	got := f.VariationsFor(700, "italic", 20, props.FontSettings{Normal: true})
	want := []font.Variation{{Tag: wghtTag, Value: 700}, {Tag: slntTag, Value: -12}, {Tag: opszTag, Value: 20}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// variableFetcher serves the fonts of testdata/variable by name.
func variableFetcher(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join("testdata", "variable", name))
}

// glyphAdvances shapes text with the face at a size in px and returns the
// advance of each glyph in 1/1024 px.
func glyphAdvances(f *Face, size float64, text string) []int32 {
	runes := []rune(text)
	buf := harfbuzz.NewBuffer()
	buf.AddRunes(runes, 0, len(runes))
	buf.ClusterLevel = harfbuzz.MonotoneCharacters
	buf.Props.Script = language.Latin
	buf.Props.Language = language.NewLanguage("en")
	buf.Props.Direction = harfbuzz.LeftToRight
	buf.Shape(f.HB(ToUnits(size)), HBFeatures(f.Features))
	out := make([]int32, len(buf.Pos))
	for i, p := range buf.Pos {
		out[i] = p.XAdvance
	}
	return out
}

func TestFontStyleSelectsVariableAxes(t *testing.T) {
	testutil.AssertNoLogs(t)
	upright := []int32{12288, 13107, 5120, 10650, 11059}
	bold := []int32{13517, 14336, 5120, 11878, 12288}
	tests := []struct {
		file     string
		style    string
		weight   int
		settings props.FontSettings
		want     []int32
	}{
		{"var-ital.ttf", "normal", 400, props.FontSettings{Normal: true}, upright},
		{"var-ital.ttf", "normal", 700, props.FontSettings{Normal: true}, bold},
		{"var-ital.ttf", "italic", 400, props.FontSettings{Normal: true}, []int32{10650, 11469, 5120, 9011, 9421}},
		{"var-ital.ttf", "italic", 700, props.FontSettings{Normal: true}, []int32{11878, 12698, 5120, 10240, 10650}},
		{"var-ital.ttf", "oblique", 400, props.FontSettings{Normal: true}, []int32{10650, 11469, 5120, 9011, 9421}},
		{"var-ital.ttf", "oblique", 700, props.FontSettings{Normal: true}, []int32{11878, 12698, 5120, 10240, 10650}},
		{"var-ital.ttf", "italic", 400, props.FontSettings{Items: []props.FontSetting{{Tag: "ital", Value: 0}, {Tag: "slnt", Value: 0}}}, upright},
		{"var-ital.ttf", "normal", 400, props.FontSettings{Items: []props.FontSetting{{Tag: "ital", Value: 1}, {Tag: "slnt", Value: -6}}},
			[]int32{10650, 11469, 5120, 9011, 9421}},
		{"var-slnt.ttf", "normal", 400, props.FontSettings{Normal: true}, upright},
		{"var-slnt.ttf", "normal", 700, props.FontSettings{Normal: true}, bold},
		{"var-slnt.ttf", "italic", 400, props.FontSettings{Normal: true}, []int32{11469, 12288, 5120, 9830, 10240}},
		{"var-slnt.ttf", "italic", 700, props.FontSettings{Normal: true}, []int32{12698, 13517, 5120, 11059, 11469}},
		{"var-slnt.ttf", "oblique", 400, props.FontSettings{Normal: true}, []int32{11469, 12288, 5120, 9830, 10240}},
		{"var-slnt.ttf", "oblique", 700, props.FontSettings{Normal: true}, []int32{12698, 13517, 5120, 11059, 11469}},
		{"var-slnt.ttf", "italic", 400, props.FontSettings{Items: []props.FontSetting{{Tag: "ital", Value: 0}, {Tag: "slnt", Value: 0}}}, upright},
		{"var-slnt.ttf", "normal", 400, props.FontSettings{Items: []props.FontSetting{{Tag: "ital", Value: 1}, {Tag: "slnt", Value: -6}}},
			[]int32{11878, 12698, 5120, 10240, 10650}},
	}
	for _, tc := range tests {
		t.Run(tc.file+"/"+tc.style, func(t *testing.T) {
			fc := newTestConfiguration(t)
			if err := fc.AddFontFace(FontFaceRule{Family: "var", Src: []Source{{Value: tc.file}}}, variableFetcher); err != nil {
				t.Fatal(err)
			}
			d := Description{Families: []string{"var"}, Weight: tc.weight, Style: tc.style, Size: 20, Variations: tc.settings}
			f := fc.Resolver(d, "en").Face('A')
			if f == nil {
				t.Fatal("no face")
			}
			if got := glyphAdvances(f, 20, "AB ab"); !slices.Equal(got, tc.want) {
				t.Errorf("advances = %v, want %v (variations %v)", got, tc.want, f.Variations)
			}
		})
	}
}

func segmentMap(pairs ...[2]tables.Coord) tables.SegmentMaps {
	var m tables.SegmentMaps
	for _, p := range pairs {
		m.AxisValueMaps = append(m.AxisValueMaps, tables.AxisValueMap{FromCoordinate: p[0], ToCoordinate: p[1]})
	}
	return m
}

func TestNormalizedCoordinatesRoundThroughSixteenDotSixteen(t *testing.T) {
	identity := segmentMap([2]tables.Coord{-16384, -16384}, [2]tables.Coord{0, 0}, [2]tables.Coord{16384, 16384})
	// Inter: opsz 14..32 and a wght axis with an avar mapping.
	interAxes := []Axis{{Tag: opszTag, Min: 14, Default: 14, Max: 32}, {Tag: wghtTag, Min: 100, Default: 400, Max: 900}}
	interAvar := []tables.SegmentMaps{identity, segmentMap(
		[2]tables.Coord{-16384, -16384}, [2]tables.Coord{0, 0}, [2]tables.Coord{3277, 2949},
		[2]tables.Coord{6554, 5898}, [2]tables.Coord{9830, 8847}, [2]tables.Coord{13107, 12452},
		[2]tables.Coord{16384, 16384})}
	// Roboto Flex: opsz 8..144 with an avar mapping.
	flexAxes := []Axis{{Tag: opszTag, Min: 8, Default: 14, Max: 144}}
	flexAvar := []tables.SegmentMaps{segmentMap(
		[2]tables.Coord{-16384, -16384}, [2]tables.Coord{0, 0}, [2]tables.Coord{2773, 8061},
		[2]tables.Coord{8822, 15499}, [2]tables.Coord{16384, 16384})}
	// Source Serif 4: opsz 8..60 without a mapping of its own.
	serifAxes := []Axis{{Tag: wghtTag, Min: 200, Default: 400, Max: 900}, {Tag: opszTag, Min: 8, Default: 20, Max: 60}}
	serifAvar := []tables.SegmentMaps{segmentMap(
		[2]tables.Coord{-16384, -16384}, [2]tables.Coord{-8192, -10354}, [2]tables.Coord{0, 0},
		[2]tables.Coord{6554, 5407}, [2]tables.Coord{9830, 11599}, [2]tables.Coord{16384, 16384}), identity}

	tests := []struct {
		name string
		axes []Axis
		avar []tables.SegmentMaps
		vars []font.Variation
		want []tables.Coord
	}{
		{"opsz 16", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 16}}, []tables.Coord{1821, 0}},
		{"opsz 15", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 15}}, []tables.Coord{910, 0}},
		{"opsz 15.5", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 15.5}}, []tables.Coord{1365, 0}},
		{"opsz 17", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 17}}, []tables.Coord{2731, 0}},
		{"opsz 18.666 px", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: float32(FromUnits(ToUnits(18.6667)))}}, []tables.Coord{4247, 0}},
		{"opsz 19", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 19}}, []tables.Coord{4551, 0}},
		{"opsz 20", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 20}}, []tables.Coord{5461, 0}},
		{"opsz 22", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 22}}, []tables.Coord{7282, 0}},
		{"opsz 24", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 24}}, []tables.Coord{9102, 0}},
		{"opsz 28", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 28}}, []tables.Coord{12743, 0}},
		{"opsz clamped", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 33}}, []tables.Coord{16384, 0}},
		{"opsz below minimum", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 13.33203125}}, []tables.Coord{0, 0}},
		{"wght 300", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 16}, {Tag: wghtTag, Value: 300}}, []tables.Coord{1821, -5461}},
		{"wght 500", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 16}, {Tag: wghtTag, Value: 500}}, []tables.Coord{1821, 2949}},
		{"wght 650", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 16}, {Tag: wghtTag, Value: 650}}, []tables.Coord{1821, 7373}},
		{"wght 100", interAxes, interAvar, []font.Variation{{Tag: wghtTag, Value: 100}}, []tables.Coord{0, -16384}},
		{"mapped opsz 9", flexAxes, flexAvar, []font.Variation{{Tag: opszTag, Value: 9}}, []tables.Coord{-13653}},
		{"mapped opsz 10", flexAxes, flexAvar, []font.Variation{{Tag: opszTag, Value: 10}}, []tables.Coord{-10923}},
		{"mapped opsz 16", flexAxes, flexAvar, []font.Variation{{Tag: opszTag, Value: 16}}, []tables.Coord{733}},
		{"mapped opsz 20", flexAxes, flexAvar, []font.Variation{{Tag: opszTag, Value: 20}}, []tables.Coord{2199}},
		{"mapped opsz 30", flexAxes, flexAvar, []font.Variation{{Tag: opszTag, Value: 30}}, []tables.Coord{5862}},
		{"mapped opsz 48", flexAxes, flexAvar, []font.Variation{{Tag: opszTag, Value: 48}}, []tables.Coord{9920}},
		{"mapped opsz 72", flexAxes, flexAvar, []font.Variation{{Tag: opszTag, Value: 72}}, []tables.Coord{13640}},
		{"mapped opsz 100", flexAxes, flexAvar, []font.Variation{{Tag: opszTag, Value: 100}}, []tables.Coord{15735}},
		{"opsz below default 9", serifAxes, serifAvar, []font.Variation{{Tag: opszTag, Value: 9}}, []tables.Coord{0, -15019}},
		{"opsz below default 11", serifAxes, serifAvar, []font.Variation{{Tag: opszTag, Value: 11}}, []tables.Coord{0, -12288}},
		{"opsz 21", serifAxes, serifAvar, []font.Variation{{Tag: opszTag, Value: 21}}, []tables.Coord{0, 410}},
		{"opsz 30", serifAxes, serifAvar, []font.Variation{{Tag: opszTag, Value: 30}}, []tables.Coord{0, 4096}},
		{"no avar", flexAxes, nil, []font.Variation{{Tag: opszTag, Value: 16}}, []tables.Coord{252}},
		{"later value wins", interAxes, interAvar, []font.Variation{{Tag: opszTag, Value: 20}, {Tag: opszTag, Value: 16}}, []tables.Coord{1821, 0}},
		{"unknown axis ignored", interAxes, interAvar, []font.Variation{{Tag: slntTag, Value: -10}}, []tables.Coord{0, 0}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizedCoords(tc.axes, tc.avar, tc.vars); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInstanceUsesHarfBuzzNormalization(t *testing.T) {
	f, err := NewFace(mustRead(t, "var-slnt.ttf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	// Rounding straight to 2.14 would give 218 and -14746.
	inst := f.Instance([]font.Variation{{Tag: wghtTag, Value: 404}, {Tag: slntTag, Value: -10.8}})
	if got, want := inst.GoText.Coords(), []tables.Coord{219, -14745}; !slices.Equal(got, want) {
		t.Errorf("coords = %v, want %v", got, want)
	}
	if got := f.Instance(nil).GoText.Coords(); len(got) != 0 {
		t.Errorf("coords without variations = %v, want none", got)
	}
}

func mustRead(t testing.TB, name string) []byte {
	t.Helper()
	data, err := variableFetcher(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
