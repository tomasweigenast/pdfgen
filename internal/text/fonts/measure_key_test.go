package fonts

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// textKey is a readable rendering of everything appendKey keeps: two specs
// get the same binary key exactly when they get the same text key.
func textKey(s Spec) string {
	d, f := s.Font, s.Features
	return fmt.Sprintf("%q|%d|%q|%q|%#v|%q|%q|%q|%q|%q|%q|%#v|%q",
		d.Families, d.Weight, d.Style, d.Stretch, d.Variations,
		f.Ligatures, f.Position, f.Caps, f.Numeric, f.Alternates, f.EastAsian,
		f.Settings, s.Language())
}

func keySettings(normal bool, items ...props.FontSetting) props.FontSettings {
	return props.FontSettings{Normal: normal, Items: items}
}

// keyCorpus returns specs that differ in each property appendKey reads,
// alone and combined, with names that contain separators and values that
// print alike.
func keyCorpus() []Spec {
	mutations := [][]func(*Spec){
		{
			func(s *Spec) { s.Font.Families = nil },
			func(s *Spec) { s.Font.Families = []string{""} },
			func(s *Spec) { s.Font.Families = []string{"", ""} },
			func(s *Spec) { s.Font.Families = []string{"a b", "testfont"} },
			func(s *Spec) { s.Font.Families = []string{"a", "b", "testfont"} },
			func(s *Spec) { s.Font.Families = []string{"a|b", "testfont"} },
			func(s *Spec) { s.Font.Families = []string{`a" "b`, "testfont"} },
			func(s *Spec) { s.Font.Families = []string{"a\x00b", "testfont"} },
			func(s *Spec) { s.Font.Families = []string{"a\x01", "testfont"} },
			func(s *Spec) { s.Font.Families = []string{"testfont", "serif"} },
		},
		{
			func(s *Spec) { s.Font.Weight = 0 },
			func(s *Spec) { s.Font.Weight = 700 },
			func(s *Spec) { s.Font.Weight = -1 },
			func(s *Spec) { s.Font.Weight = math.MaxInt },
		},
		{
			func(s *Spec) { s.Font.Style = "italic" },
			func(s *Spec) { s.Font.Style = "oblique" },
			func(s *Spec) { s.Font.Stretch = "condensed" },
			func(s *Spec) { s.Font.Stretch = "italic" },
		},
		{
			func(s *Spec) { s.Font.Variations = keySettings(true) },
			func(s *Spec) { s.Font.Variations = props.FontSettings{Items: []props.FontSetting{}} },
			func(s *Spec) { s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wght", Value: 500}) },
			func(s *Spec) { s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wght", Value: 500.5}) },
			func(s *Spec) { s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wdth", Value: 500}) },
			func(s *Spec) {
				s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wght", Value: math.Copysign(0, -1)})
			},
			func(s *Spec) { s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wght", Value: 0}) },
			func(s *Spec) {
				s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wght", Value: 1}, props.FontSetting{Tag: "wdth", Value: 2})
			},
			func(s *Spec) {
				s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wdth", Value: 2}, props.FontSetting{Tag: "wght", Value: 1})
			},
		},
		{
			func(s *Spec) { s.Features.Ligatures = props.Keywords{"none"} },
			func(s *Spec) { s.Features.Ligatures = props.Keywords{} },
			func(s *Spec) { s.Features.Ligatures = props.Keywords{"no-common-ligatures", "contextual"} },
			func(s *Spec) { s.Features.Numeric = props.Keywords{"no-common-ligatures"} },
			func(s *Spec) { s.Features.EastAsian = props.Keywords{"jis78"} },
			func(s *Spec) { s.Features.EastAsian = props.Keywords{"jis78", ""} },
		},
		{
			func(s *Spec) { s.Features.Position = "sub" },
			func(s *Spec) { s.Features.Caps = "sub" },
			func(s *Spec) { s.Features.Caps = "small-caps" },
			func(s *Spec) { s.Features.Alternates = "historical-forms" },
		},
		{
			func(s *Spec) { s.Features.Settings = keySettings(true) },
			func(s *Spec) { s.Features.Settings = props.FontSettings{Items: []props.FontSetting{}} },
			func(s *Spec) { s.Features.Settings = keySettings(false, props.FontSetting{Tag: "liga", Value: 0}) },
			func(s *Spec) { s.Features.Settings = keySettings(false, props.FontSetting{Tag: "liga", Value: 1}) },
			func(s *Spec) { s.Features.Settings = keySettings(false, props.FontSetting{Tag: "liga|", Value: 1}) },
		},
		{
			func(s *Spec) { s.Lang = "fr" },
			func(s *Spec) { s.Lang = "tur" },
			func(s *Spec) { s.LanguageOverride = props.KeywordOrString{String: "TRK"} },
			func(s *Spec) { s.LanguageOverride = props.KeywordOrString{Keyword: "normal"} },
		},
		{
			// Left out of the key.
			func(s *Spec) { s.Features.Kerning = "none" },
			func(s *Spec) { s.Font.Size = 13.333 },
		},
	}
	base := testSpec(16)
	specs := []Spec{base}
	for _, group := range mutations {
		for _, m := range group {
			s := base
			m(&s)
			specs = append(specs, s)
		}
	}
	r := rand.New(rand.NewPCG(1, 2))
	for range 600 {
		s := base
		for _, group := range mutations {
			if r.IntN(2) == 0 {
				group[r.IntN(len(group))](&s)
			}
		}
		specs = append(specs, s)
	}
	return specs
}

func TestSpecKeysSeparateWhatTheirPropertiesSeparate(t *testing.T) {
	specs := keyCorpus()
	byText := map[string]string{}
	byKey := map[string]string{}
	for _, s := range specs {
		text, key := textKey(s), string(s.appendKey(nil))
		if k, ok := byText[text]; ok && k != key {
			t.Errorf("specs with the same properties got different keys: %s", text)
		}
		if other, ok := byKey[key]; ok && other != text {
			t.Errorf("key collision between\n%s\n%s", other, text)
		}
		byText[text], byKey[key] = key, text
	}
	if len(byKey) < 100 {
		t.Fatalf("only %d distinct keys in the corpus", len(byKey))
	}
}

func TestSpecKeyCollisions(t *testing.T) {
	pairs := []struct {
		name string
		a, b func(*Spec)
	}{
		{"family split at a space", func(s *Spec) { s.Font.Families = []string{"a b"} },
			func(s *Spec) { s.Font.Families = []string{"a", "b"} }},
		{"family that contains a length byte", func(s *Spec) { s.Font.Families = []string{"a\x01b"} },
			func(s *Spec) { s.Font.Families = []string{"a", "b"} }},
		{"family that swallows the weight", func(s *Spec) { s.Font.Families = []string{"a\x00"}; s.Font.Weight = 0 },
			func(s *Spec) { s.Font.Families = []string{"a"}; s.Font.Weight = 0; s.Font.Style = "\x00" }},
		{"style and stretch", func(s *Spec) { s.Font.Style = "condensed" },
			func(s *Spec) { s.Font.Stretch = "condensed" }},
		{"position and caps", func(s *Spec) { s.Features.Position = "sub" },
			func(s *Spec) { s.Features.Caps = "sub" }},
		{"ligatures and numeric", func(s *Spec) { s.Features.Ligatures = props.Keywords{"x"} },
			func(s *Spec) { s.Features.Numeric = props.Keywords{"x"} }},
		{"two keywords or one", func(s *Spec) { s.Features.EastAsian = props.Keywords{"a", "b"} },
			func(s *Spec) { s.Features.EastAsian = props.Keywords{"ab"} }},
		{"variations and features", func(s *Spec) { s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wght", Value: 1}) },
			func(s *Spec) { s.Features.Settings = keySettings(false, props.FontSetting{Tag: "wght", Value: 1}) }},
		{"normal settings", func(s *Spec) { s.Features.Settings = keySettings(true) },
			func(s *Spec) { s.Features.Settings = keySettings(false) }},
		{"no items or an empty list", func(s *Spec) { s.Font.Variations = props.FontSettings{} },
			func(s *Spec) { s.Font.Variations = props.FontSettings{Items: []props.FontSetting{}} }},
		{"setting value", func(s *Spec) {
			s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wght", Value: math.Nextafter(0.3, 1)})
		},
			func(s *Spec) { s.Font.Variations = keySettings(false, props.FontSetting{Tag: "wght", Value: 0.3}) }},
		{"setting order", func(s *Spec) {
			s.Features.Settings = keySettings(false, props.FontSetting{Tag: "a", Value: 1}, props.FontSetting{Tag: "b", Value: 1})
		}, func(s *Spec) {
			s.Features.Settings = keySettings(false, props.FontSetting{Tag: "b", Value: 1}, props.FontSetting{Tag: "a", Value: 1})
		}},
		{"language", func(s *Spec) { s.Lang = "fr" }, func(s *Spec) { s.Lang = "fr-CA" }},
	}
	for _, p := range pairs {
		a, b := testSpec(16), testSpec(16)
		p.a(&a)
		p.b(&b)
		if string(a.appendKey(nil)) == string(b.appendKey(nil)) {
			t.Errorf("%s: specs share a key", p.name)
		}
	}
}

// TestMeasuresOfTheCorpusMatchUncachedMeasures measures every spec of the
// corpus through one configuration, which reuses entries between specs
// that share a key, and checks each against a measure taken without the
// cache.
func TestMeasuresOfTheCorpusMatchUncachedMeasures(t *testing.T) {
	fc := newMeasureConfiguration(t)
	specs := keyCorpus()
	for i, s := range specs {
		if i%3 == 0 {
			s.Font.Size = float64(8 + i%5)
		}
		var want Metrics
		if face := fc.Query(s.Font, s.Language(), ' '); face != nil {
			want = face.Metrics(s.Font.Size)
		}
		wantH, wantB := want.Strut(nil)
		if h, b := fc.Strut(s, LineHeight{Normal: true}); h != wantH || b != wantB {
			t.Errorf("%s at %v: Strut = %v, %v; want %v, %v", textKey(s), s.Font.Size, h, b, wantH, wantB)
		}
		for _, unit := range []string{"ex", "ch", "cap", "ic"} {
			r, _ := RatioCharacter(unit)
			d := s.Font
			d.Size = ratioSize
			wantRatio := 0.5
			if face := fc.Query(d, s.Language(), r); face != nil {
				wantRatio = face.CharacterRatio(unit, s.Language(), s.FontFeatures())
			}
			if got := fc.CharacterRatio(s, unit); got != wantRatio {
				t.Errorf("%s: %s = %v, want %v", textKey(s), unit, got, wantRatio)
			}
		}
	}
}

func TestFontSizesKeepTheirOwnMetrics(t *testing.T) {
	fc := newMeasureConfiguration(t)
	sizes := []float64{16, 16.000000000000004, 1e-300, math.MaxFloat64}
	for _, size := range sizes {
		fc.Strut(testSpec(size), LineHeight{Normal: true})
	}
	if n := len(fc.metrics); n != len(sizes) {
		t.Errorf("%d cached metrics for %d sizes, want %d", n, len(sizes), len(sizes))
	}
	for _, size := range sizes {
		want := fc.Query(testSpec(size).Font, "", ' ').Metrics(size)
		if got := fc.fontMetrics(testSpec(size)); got != want {
			t.Errorf("size %s: metrics %+v, want %+v", strconv.FormatFloat(size, 'g', -1, 64), got, want)
		}
	}
}

func TestCachedMeasuresDoNotAllocate(t *testing.T) {
	fc := newMeasureConfiguration(t)
	spec := testSpec(16)
	spec.Font.Families = []string{"Some Long Family Name", "Another Family", "testfont"}
	spec.Features.Settings = keySettings(false, props.FontSetting{Tag: "liga", Value: 0})
	spec.Lang = "en"
	fc.Strut(spec, LineHeight{Normal: true})
	fc.CharacterRatio(spec, "ex")
	if n := testing.AllocsPerRun(100, func() { fc.Strut(spec, LineHeight{Normal: true}) }); n != 0 {
		t.Errorf("Strut from the cache allocates %v times", n)
	}
	if n := testing.AllocsPerRun(100, func() { fc.CharacterRatio(spec, "ex") }); n != 0 {
		t.Errorf("CharacterRatio from the cache allocates %v times", n)
	}
}
