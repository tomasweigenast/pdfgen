package fonts

import (
	"fmt"
	"testing"
)

// The @font-face fonts registered past the limit are forgotten once no
// document holds the configuration, and a new generation starts.
func TestTrimForgetsFontFacesOnceReleased(t *testing.T) {
	fc := newTestConfiguration(t)
	for i := range maxKeptRules + 1 {
		addTestFont(t, fc, FontFaceRule{Family: fmt.Sprint("f", i)})
	}
	release := fc.Hold()
	fc.Trim()
	if fc.Query(Description{Families: []string{"f0"}, Size: 10}, "", 'a') == nil || fc.Generation() != 0 {
		t.Fatal("the fonts of a held configuration were forgotten")
	}
	release()
	release()
	if !fc.Trim() {
		t.Fatal("nothing was forgotten")
	}
	if len(fc.faces) != 0 || len(fc.rules) != 0 || fc.Generation() != 1 {
		t.Errorf("%d families and %d rules kept, generation %d", len(fc.faces), len(fc.rules), fc.Generation())
	}
	// The same rule registers its font again.
	addTestFont(t, fc, FontFaceRule{Family: "f0"})
	if fc.Query(Description{Families: []string{"f0"}, Size: 10}, "", 'a') == nil {
		t.Error("the font registered again is not found")
	}
	if fc.Trim() {
		t.Error("a configuration within its limits was trimmed")
	}
}

// What was resolved and measured is forgotten past its limit, even while
// documents hold the configuration, and the fonts are kept.
func TestTrimForgetsWhatWasResolved(t *testing.T) {
	fc := newTestConfiguration(t)
	addTestFont(t, fc, FontFaceRule{Family: "kept"})
	defer fc.Hold()()
	for i := range maxKeptEntries / 4 {
		fc.Resolver(Description{Families: []string{fmt.Sprint("missing", i), "kept"}, Size: 10}, "").Face('a')
	}
	face := fc.Query(Description{Families: []string{"kept"}, Size: 10}, "", 'a')
	if fc.Trim() {
		t.Fatal("trimmed within the limits")
	}
	for i := range maxKeptSizes + 1 {
		face.HB(int32(1024 + i))
	}
	if !fc.Trim() {
		t.Fatal("nothing was forgotten")
	}
	if len(fc.resolved) != 0 || len(face.hb) != 0 {
		t.Errorf("%d resolved descriptions and %d sizes kept", len(fc.resolved), len(face.hb))
	}
	if fc.Query(Description{Families: []string{"kept"}, Size: 10}, "", 'a') != face || fc.Generation() != 0 {
		t.Error("the font of the held configuration changed")
	}
}

// Each family resolved counts toward the limit of what is remembered.
func TestTrimCountsResolvedDescriptions(t *testing.T) {
	fc := newTestConfiguration(t)
	for i := range maxKeptEntries/2 + 1 {
		fc.Resolver(Description{Families: []string{fmt.Sprint("missing", i)}, Size: 10}, "").Face('a')
	}
	if !fc.Trim() || len(fc.resolved) != 0 {
		t.Errorf("%d resolved descriptions kept past the limit", len(fc.resolved))
	}
}
