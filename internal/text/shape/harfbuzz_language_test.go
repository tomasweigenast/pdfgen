package shape

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
)

func TestHarfBuzzLanguageSensitiveLigature(t *testing.T) {
	needHarfBuzz(t)
	face := loadFace(t, hbTestdata(t, "roboto.ttf"))
	h := NewHarfBuzz(HarfBuzzLimits{})
	for _, tc := range []struct {
		lang language.Language
		want []uint32
	}{
		{"en-US", []uint32{30}},
		{"tr", []uint32{22, 23}},
		{"tr-TR-u-ca-gregory", []uint32{22, 23}},
		{"en-x-font-hbottrk", []uint32{22, 23}},
	} {
		t.Run(string(tc.lang), func(t *testing.T) {
			run := Run{Face: face, Text: []rune("fi"), End: 2, Size: 16, Lang: tc.lang}
			glyphs := h.Shape(run)
			ids := make([]uint32, len(glyphs))
			for i, glyph := range glyphs {
				ids[i] = glyph.ID
			}
			if !slices.Equal(ids, tc.want) {
				t.Errorf("glyph IDs = %v, want %v", ids, tc.want)
			}
		})
	}
}

func TestHarfBuzzBoundsLanguagesAtBridge(t *testing.T) {
	needHarfBuzz(t)

	// Exercise the process-wide budget without consuming it for other tests.
	hbLanguages.mu.Lock()
	full, reduced, system := hbLanguages.full, hbLanguages.reduced, hbLanguages.system
	hbLanguages.full, hbLanguages.reduced, hbLanguages.system = nil, nil, nil
	hbLanguages.mu.Unlock()
	t.Cleanup(func() {
		hbLanguages.mu.Lock()
		hbLanguages.full, hbLanguages.reduced, hbLanguages.system = full, reduced, system
		hbLanguages.mu.Unlock()
	})

	face := loadFace(t, hbTestdata(t, "roboto.ttf"))
	h := NewHarfBuzz(HarfBuzzLimits{})
	seen := map[string]bool{}
	calls := 0
	h.cache.shapeEachHook = func(_ *harfbuzz.Shaper, _ []*harfbuzz.Font, runs []harfbuzz.Run, _ []harfbuzz.Glyph, counts []int) (int, error) {
		for _, run := range runs {
			seen[run.Language] = true
			calls++
		}
		clear(counts)
		return 0, nil
	}

	run := Run{Face: face, Text: []rune("fi"), End: 2, Size: 16}
	const total = 16000
	for i := range total {
		run.Lang = language.Language(fmt.Sprintf("%c%c%c-x-hbot%04x", 'a'+i%26, 'a'+i/26%26, 'a'+i/676, i))
		h.Shape(run)
	}
	if calls != total {
		t.Fatalf("bridge received %d runs, want %d", calls, total)
	}
	const maxLanguages = hbMaxLanguages + hbMaxReducedLanguages + hbMaxSystemLanguages + 26*26 + 1
	if len(seen) > maxLanguages || !seen["und"] {
		t.Errorf("bridge received %d distinct languages, want at most %d including und (present: %t)", len(seen), maxLanguages, seen["und"])
	}

	t.Run("traditional Chinese after the flood", func(t *testing.T) {
		clear(seen)
		run.Lang = "zh-Hant-TW"
		h.Shape(run)
		// Bare zh selects simplified Chinese. The script or region must
		// still select traditional Chinese even after the budget fills.
		if seen["zh"] || seen["und"] || seen[""] || len(seen) != 1 {
			t.Errorf("bridge language for %q = %v, want a traditional Chinese tag", run.Lang, seen)
		}
	})

	h.cache.shapeEachHook = nil
	run.Lang = "tr-TR"
	if got := h.Shape(run); len(got) != 2 || got[0].ID != 22 || got[1].ID != 23 {
		t.Errorf("shaping fi in %q after the flood gave %v, want glyph IDs [22 23]", run.Lang, got)
	}
}
