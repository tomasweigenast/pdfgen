package fonts

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
)

// fakeFootprint describes an installed face without a font file.
func fakeFootprint(family string, style font.Style, weight font.Weight, runes string, langs ...string) fontscan.Footprint {
	fp := fontscan.Footprint{
		Location: fontscan.Location{File: family},
		Family:   font.NormalizeFamily(family),
		Aspect:   font.Aspect{Style: style, Weight: weight, Stretch: font.StretchNormal},
	}
	for _, r := range runes {
		fp.Runes.Add(r)
	}
	for _, l := range langs {
		id, ok := language.NewLangID(language.NewLanguage(l))
		if !ok {
			panic("unknown language " + l)
		}
		fp.Langs.Add(id)
	}
	return fp
}

func withFootprints(fps ...fontscan.Footprint) *FontConfiguration {
	fc := NewFontConfiguration(WithoutSystemFonts())
	fc.footprints = fps
	return fc
}

func langID(t *testing.T, tag string) language.LangID {
	t.Helper()
	id := lookupLanguage(tag)
	if id == 0 {
		t.Fatalf("unknown language %q", tag)
	}
	return id
}

// firstFallback returns the family of the first candidate with a glyph for
// r, or "" when there is none.
func firstFallback(fc *FontConfiguration, d Description, lang language.LangID, r rune) string {
	for _, i := range fc.fallbackCandidates(d, lang) {
		if fc.footprints[i].Runes.Contains(r) {
			return fc.footprints[i].Family
		}
	}
	return ""
}

func TestSubstitutedFamiliesKeepTheirBinding(t *testing.T) {
	ranks := substitutedFamilies([]string{"Times New Roman"}, langID(t, "en"))
	tnr, ok := ranks[font.NormalizeFamily("Times New Roman")]
	if !ok || tnr.strong != 0 {
		t.Fatalf("Times New Roman = %+v, %v; want strong at 0", tnr, ok)
	}
	hiragino, ok1 := ranks[font.NormalizeFamily("Hiragino Mincho ProN")]
	songti, ok2 := ranks[font.NormalizeFamily("Songti SC")]
	if !ok1 || !ok2 {
		t.Fatalf("serif substitutes missing: Hiragino Mincho ProN %v, Songti SC %v", ok1, ok2)
	}
	if hiragino.strong >= 0 || songti.strong >= 0 || hiragino.weak < 0 || hiragino.weak >= songti.weak {
		t.Errorf("Hiragino Mincho ProN = %+v, Songti SC = %+v; want both weak, Hiragino first", hiragino, songti)
	}
	if _, ok := ranks["notafamily"]; ok {
		t.Error("unlisted family has a rank")
	}
}

func TestFallbackOrderPutsFamilyBeforeWeight(t *testing.T) {
	fc := withFootprints(
		fakeFootprint("Times New Roman", font.StyleNormal, 400, "ab", "en"),
		fakeFootprint("Songti SC", font.StyleNormal, 400, "ab\u2010", "en", "zh-cn"),
		fakeFootprint("Hiragino Mincho ProN", font.StyleNormal, 300, "ab\u2010", "en", "ja"),
		fakeFootprint("Hiragino Mincho ProN", font.StyleNormal, 600, "ab\u2010", "en", "ja"),
	)
	d := Description{Families: []string{"Times New Roman"}}
	if got := firstFallback(fc, d, langID(t, "en"), '\u2010'); got != "hiraginominchopron" {
		t.Errorf("fallback for U+2010 = %q, want hiraginominchopron", got)
	}
}

func TestFallbackOrderPromotesTheFirstFontOfTheLanguage(t *testing.T) {
	fc := withFootprints(
		fakeFootprint("Times New Roman", font.StyleNormal, 400, "ab", "en"),
		fakeFootprint("Hiragino Mincho ProN", font.StyleNormal, 300, "ab中", "en", "ja"),
		fakeFootprint("Songti SC", font.StyleNormal, 400, "ab中", "en", "zh-cn"),
	)
	d := Description{Families: []string{"Times New Roman"}}
	if got := firstFallback(fc, d, langID(t, "zh"), '中'); got != "songtisc" {
		t.Errorf("fallback for zh = %q, want songtisc", got)
	}
	if got := firstFallback(fc, d, langID(t, "ja"), '中'); got != "hiraginominchopron" {
		t.Errorf("fallback for ja = %q, want hiraginominchopron", got)
	}
}

func TestFallbackOrderKeepsRequestedFamiliesFirst(t *testing.T) {
	fc := withFootprints(
		fakeFootprint("Songti SC", font.StyleNormal, 400, "中", "zh-cn"),
		fakeFootprint("Times New Roman", font.StyleNormal, 400, "中", "en"),
	)
	d := Description{Families: []string{"Times New Roman"}}
	if got := firstFallback(fc, d, langID(t, "zh"), '中'); got != "timesnewroman" {
		t.Errorf("fallback = %q, want the requested family timesnewroman", got)
	}
}

func TestFallbackOrderSortsFacesOfAFamilyByStyleThenWeight(t *testing.T) {
	fc := withFootprints(
		fakeFootprint("Songti SC", font.StyleNormal, 900, "x", "zh-cn"),
		fakeFootprint("Songti SC", font.StyleItalic, 400, "x", "zh-cn"),
		fakeFootprint("Songti SC", font.StyleNormal, 700, "x", "zh-cn"),
		fakeFootprint("Songti SC", font.StyleNormal, 300, "x", "zh-cn"),
		fakeFootprint("Songti SC", font.StyleNormal, 500, "x", "zh-cn"),
	)
	d := Description{Families: []string{"Times New Roman"}}
	var got []string
	for _, i := range fc.fallbackCandidates(d, 0) {
		got = append(got, fmt.Sprint(fc.footprints[i].Aspect))
	}
	want := []string{
		fmt.Sprint(font.Aspect{Style: font.StyleNormal, Weight: 500, Stretch: font.StretchNormal}),
		fmt.Sprint(font.Aspect{Style: font.StyleNormal, Weight: 300, Stretch: font.StretchNormal}),
		fmt.Sprint(font.Aspect{Style: font.StyleNormal, Weight: 700, Stretch: font.StretchNormal}),
		fmt.Sprint(font.Aspect{Style: font.StyleNormal, Weight: 900, Stretch: font.StretchNormal}),
		fmt.Sprint(font.Aspect{Style: font.StyleItalic, Weight: 400, Stretch: font.StretchNormal}),
	}
	if !slices.Equal(got, want) {
		t.Errorf("faces = %v, want %v", got, want)
	}
}

func TestFallbackOrderLeavesUnlistedFamiliesOut(t *testing.T) {
	fc := withFootprints(fakeFootprint("Not A Substitute", font.StyleNormal, 400, "\u2010", "en"))
	d := Description{Families: []string{"Times New Roman"}}
	if got := fc.fallbackCandidates(d, langID(t, "en")); len(got) != 0 {
		t.Errorf("candidates = %v, want none", got)
	}
}

func TestFallbackLanguage(t *testing.T) {
	for _, tt := range []struct {
		lang   string
		script language.Script
		want   string
	}{
		{"en", language.Common, "en"},
		{"en", language.Latin, "en"},
		{"ja", language.Han, "ja"},
		{"en", language.Devanagari, "hi"},
		{"", language.Devanagari, "hi"},
		{"en", language.Han, ""},
		{"", language.Common, ""},
		{"zh", language.Han, "zh"},
		{"x-unknown", language.Latin, "en"},
	} {
		got := fallbackLanguage(tt.lang, tt.script)
		var name string
		if got != 0 {
			name = string(got.Language().Primary())
		}
		if name != tt.want {
			t.Errorf("fallbackLanguage(%q, %v) = %q, want %q", tt.lang, tt.script, name, tt.want)
		}
	}
}

func TestGenericFamilyStandsForItsFirstInstalledSubstitute(t *testing.T) {
	fc := withFootprints(
		fakeFootprint("Times", font.StyleNormal, 400, "a", "en"),
		fakeFootprint("Times New Roman", font.StyleNormal, 400, "a", "en"),
		fakeFootprint("Hiragino Mincho ProN", font.StyleNormal, 300, "a", "en"),
	)
	for _, family := range []string{"serif", "Serif"} {
		if got := fc.genericFamily(family); got != "timesnewroman" {
			t.Errorf("%s = %q, want timesnewroman", family, got)
		}
	}
	if got := withFootprints().genericFamily("serif"); got != "" {
		t.Errorf("serif without fonts = %q, want none", got)
	}
}

// fontconfig sorts fallback fonts by family before style and weight. With
// its default configuration on macOS, the first substitute of Times New
// Roman and of serif that has U+2010 HYPHEN is Hiragino Mincho ProN, whose
// only weights are 300 and 600, ahead of Songti SC, which has a regular
// face.
func TestFallbackPrefersFamilyOrderOverWeight(t *testing.T) {
	fc := withSystemFonts(t)
	for _, family := range []string{"Times New Roman", "serif"} {
		t.Run(family, func(t *testing.T) {
			want := fcMatchFamily(t, family+":lang=en:charset=2010")
			if want == "" {
				want = "Hiragino Mincho ProN"
			}
			for _, f := range []string{"Times New Roman", want} {
				if _, ok := fc.system().FindSystemFont(f); !ok {
					t.Skipf("%s is not installed", f)
				}
			}

			f := fc.Query(Description{Families: []string{family}}, "en", '\u2010')
			if f == nil {
				t.Fatal("no face")
			}
			if !f.HasGlyph('\u2010') {
				t.Fatalf("face %q has no glyph for U+2010", f.Family)
			}
			if font.NormalizeFamily(f.Family) != font.NormalizeFamily(want) {
				t.Errorf("U+2010 from %s: got %q, want %q", family, f.Family, want)
			}
		})
	}
	// Only the chosen face is read: not the faces passed over, such as
	// the 50 MB collection of Songti SC.
	for file := range fc.files {
		if strings.Contains(file, "Songti") {
			t.Errorf("%s was read", file)
		}
	}
}

func TestNamedFamilyUsesItsClosestFace(t *testing.T) {
	fc := withFootprints(
		fakeFootprint("Times", font.StyleItalic, 400, "a"),
		fakeFootprint("Times", font.StyleNormal, 700, "a"),
		fakeFootprint("Times", font.StyleNormal, 300, "a"),
		fakeFootprint("Other", font.StyleNormal, 400, "a"),
	)
	for _, tt := range []struct {
		d    Description
		want int
	}{
		{Description{}, 2},
		{Description{Weight: 600}, 1},
		{Description{Style: "italic"}, 0},
		{Description{Style: "oblique", Weight: 700}, 0},
	} {
		if got := fc.closestFace("times", tt.d); got != tt.want {
			t.Errorf("closestFace(%+v) = %d, want %d", tt.d, got, tt.want)
		}
	}
	if got := fc.closestFace("missing", Description{}); got != -1 {
		t.Errorf("closestFace of a missing family = %d, want -1", got)
	}
}

// fcMatchFamily returns the first family name of the font fontconfig
// matches with pattern, or "" when fc-match is not available.
func fcMatchFamily(t *testing.T, pattern string) string {
	t.Helper()
	path, err := exec.LookPath("fc-match")
	if err != nil {
		return ""
	}
	out, err := exec.Command(path, pattern, "family").Output()
	if err != nil {
		t.Logf("fc-match: %v", err)
		return ""
	}
	family, _, _ := strings.Cut(strings.TrimSpace(string(out)), ",")
	return family
}

func BenchmarkClosestFaceInALargeIndex(b *testing.B) {
	fps := make([]fontscan.Footprint, 0, 4000)
	for i := range 4000 {
		fps = append(fps, fakeFootprint(fmt.Sprintf("Family %d", i), font.StyleNormal, 400, "a"))
	}
	fps = append(fps, fakeFootprint("Times", font.StyleNormal, 400, "a"))
	fc := withFootprints(fps...)
	d := Description{Weight: 400}
	for b.Loop() {
		fc.closestFace("times", d)
	}
}
