package fonts

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unsafe"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// countingFetcher serves the test resources and counts the fetches of each
// URL.
func countingFetcher(t *testing.T) (Fetcher, map[string]int) {
	counts := map[string]int{}
	fetch := resourceFetcher(t)
	return func(url string) ([]byte, error) {
		counts[url]++
		return fetch(url)
	}, counts
}

// The rules of a rendering that name the same source, with any family or
// descriptors, load it once and share its data: a few kilobytes of rules
// must not hold a copy of a large font each.
func TestFontFaceRulesShareTheirSources(t *testing.T) {
	for _, file := range []string{"testfont.otf", "testfont.woff"} {
		t.Run(file, func(t *testing.T) {
			fc := newTestConfiguration(t)
			fetch, counts := countingFetcher(t)
			decoded := 0
			defer func(f func([]byte) ([]byte, error)) { parseWOFF = f }(parseWOFF)
			parse := parseWOFF
			parseWOFF = func(b []byte) ([]byte, error) { decoded++; return parse(b) }
			id := new(int)
			for i := range 50 {
				rule := FontFaceRule{Family: fmt.Sprintf("f%d", i), Src: []Source{{Value: file}}}
				if err := fc.AddFontFaceWith(rule, fetch, id); err != nil {
					t.Fatal(err)
				}
			}
			if counts[file] != 1 {
				t.Errorf("%s fetched %d times, want 1", file, counts[file])
			}
			if strings.HasSuffix(file, ".woff") && decoded != 1 {
				t.Errorf("WOFF decoded %d times, want 1", decoded)
			}
			first := unsafe.SliceData(fc.faces["f0"][0].face.Raw)
			for i := range 50 {
				if got := unsafe.SliceData(fc.faces[fmt.Sprintf("f%d", i)][0].face.Raw); got != first {
					t.Fatalf("rule %d has its own copy of the font", i)
				}
			}
		})
	}
}

// A source that cannot be used is not loaded again by the next rules.
func TestFontFaceFailedSourcesAreRemembered(t *testing.T) {
	fc := newTestConfiguration(t)
	calls := 0
	fetch := func(string) ([]byte, error) { calls++; return []byte("not a font"), nil }
	for i := range 20 {
		rule := FontFaceRule{Family: fmt.Sprintf("f%d", i), Src: []Source{{Value: "bad.ttf"}}}
		if err := fc.AddFontFaceWith(rule, fetch, "id"); err == nil {
			t.Fatal("a broken font was registered")
		}
	}
	if calls != 1 {
		t.Errorf("fetched %d times, want 1", calls)
	}
}

// Sources loaded through different fetchers are not shared: the second
// fetcher may not be allowed what the first was.
func TestFontFaceSourcesAreKeptByFetcher(t *testing.T) {
	fc := newTestConfiguration(t)
	fetch, counts := countingFetcher(t)
	for i, id := range []any{"a", "b", nil, nil} {
		rule := FontFaceRule{Family: fmt.Sprintf("f%d", i), Src: []Source{{Value: "testfont.otf"}}}
		if err := fc.AddFontFaceWith(rule, fetch, id); err != nil {
			t.Fatal(err)
		}
	}
	if counts["testfont.otf"] != 4 {
		t.Errorf("fetched %d times, want 4", counts["testfont.otf"])
	}
}

// Past the limits of a rendering, rules are ignored with one warning; the
// limits count again from the next rendering.
func TestFontFaceLimitsPerRendering(t *testing.T) {
	defer func(b, r int) { maxDocumentFontBytes, maxDocumentFontRules = b, r }(maxDocumentFontBytes, maxDocumentFontRules)
	size := len(readResource(t, "testfont.otf"))

	for _, tt := range []struct {
		name         string
		bytes, rules int
	}{
		{"bytes", 2*size + size/2, 100},
		{"rules", 1 << 30, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			maxDocumentFontBytes, maxDocumentFontRules = tt.bytes, tt.rules
			logs := logging.StartCapture()
			defer logs.Close()
			fc := newTestConfiguration(t)
			add := func(i int) error {
				// Distinct URLs, each a distinct source.
				rule := FontFaceRule{Family: fmt.Sprintf("f%d", i), Src: []Source{{Value: fmt.Sprintf("testfont.otf#%d", i)}}}
				return fc.AddFontFaceWith(rule, resourceFetcher(t), "id")
			}
			for i := range 2 {
				if err := add(i); err != nil {
					t.Fatalf("rule %d: %v", i, err)
				}
			}
			for i := 2; i < 6; i++ {
				if err := add(i); !errors.Is(err, ErrFontFaceUnavailable) {
					t.Errorf("rule %d past the limit: err = %v", i, err)
				}
			}
			if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "too many fonts") {
				t.Errorf("warnings: %q", w)
			}
			fc.Trim()
			if err := add(10); err != nil {
				t.Errorf("next rendering: %v", err)
			}
		})
	}
}
