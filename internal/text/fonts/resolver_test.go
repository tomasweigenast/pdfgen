package fonts

import "testing"

func TestResolverFindsTheFacesOfQuery(t *testing.T) {
	fc := newTestConfiguration(t)
	addTestFont(t, fc, FontFaceRule{
		Family:       "digits",
		UnicodeRange: []Range{{'0', '9'}},
		Variant:      FontVariant{Position: "sub"},
	})
	addTestFont(t, fc, FontFaceRule{Family: "letters"})
	descriptions := []Description{
		{Families: []string{"digits", "letters"}, Size: 16},
		{Families: []string{"digits"}, Size: 16},
		{Families: []string{"letters"}, Size: 16, Weight: 700, Style: "italic"},
		{Families: []string{"missing"}, Size: 16},
		{},
	}
	for _, d := range descriptions {
		for _, lang := range []string{"", "en"} {
			resolve := fc.Resolver(d, lang)
			for range 2 {
				for _, r := range "a5 b9éĀ中\x00\U0001F600" {
					if got, want := resolve.Face(r), fc.Query(d, lang, r); got != want {
						t.Errorf("%v %q %q: got %p, want %p", d.Families, lang, r, got, want)
					}
				}
			}
		}
	}
}

func TestResolverSeesNewFontFaces(t *testing.T) {
	fc := newTestConfiguration(t)
	d := family("late")
	if f := fc.Resolver(d, "").Face('a'); f != nil {
		t.Fatalf("got face %q before the font is added", f.ID)
	}
	addTestFont(t, fc, FontFaceRule{Family: "late"})
	if f := fc.Resolver(d, "").Face('a'); f == nil {
		t.Error("no face after the font is added")
	}
}

func TestResolverWithSystemFonts(t *testing.T) {
	fc := withSystemFonts(t)
	d := Description{Families: []string{"serif", "no such family"}, Size: 12}
	resolve := fc.Resolver(d, "ja")
	for range 2 {
		for _, r := range "Aa1 é中あا\U0001f600" {
			if got, want := resolve.Face(r), fc.Query(d, "ja", r); got != want {
				t.Errorf("%q: got %v, want %v", r, got, want)
			}
		}
	}
}
