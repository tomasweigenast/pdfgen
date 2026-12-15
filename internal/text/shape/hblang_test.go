package shape

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestHBCanonicalLanguage(t *testing.T) {
	for _, tc := range []struct{ in, want, reduced string }{
		{"", "", ""},
		{"en", "en", "en"},
		{"EN-us", "en-us", "en"},
		{"en-Latn-US", "en-latn-us", "en"},
		{"sr-Cyrl-RS", "sr-cyrl-rs", "sr"},
		{"tr-TR", "tr-tr", "tr"},
		{"es-419", "es-419", "es"},
		{"de-1996", "de", "de"},
		{"de-CH-1996", "de-ch", "de"},
		{"zh-Hant-TW", "zh-hant-tw", "zh-hant-tw"},
		{"zh-Hant-HK", "zh-hant-hk", "zh-hant-hk"},
		{"zh-TW", "zh-tw", "zh-tw"},
		{"zh-Hans-CN", "zh-hans-cn", "zh-hans"},
		{"zh-yue", "zh-yue", "zh-yue"},
		{"zh-min-nan", "zh-min-nan", "zh-min-nan"},
		{"th-TH", "th-th", "th-th"},
		{"en-fonipa-x-private", "en-fonipa", "en-fonipa"},
		{"el-polyton", "el-polyton", "el-polyton"},
		{"en-u-ca-gregory", "en", "en"},
		{"en-a-b-x-hbot-4d594e52", "en-x-hbot-4d594e52", "en"},
		{"en-x-hbottrk", "en-x-hbottrk", "en"},
		{"x-hbot-4d594e52", "und-x-hbot-4d594e52", "und"},
		{"english", "und", "und"},
		{"x-private", "und", "und"},
		{"en_US", "", ""},
		{strings.Repeat("a", 64), "", ""},
	} {
		if got := hbCanonicalLanguage(tc.in, true); got != tc.want {
			t.Errorf("hbCanonicalLanguage(%q, true) = %q, want %q", tc.in, got, tc.want)
		}
		if got := hbCanonicalLanguage(tc.in, false); got != tc.reduced {
			t.Errorf("hbCanonicalLanguage(%q, false) = %q, want %q", tc.in, got, tc.reduced)
		}
	}
}

func TestHBLanguageBounded(t *testing.T) {
	var set hbLanguageSet
	const limit = 256
	seen := map[string]bool{}
	for i := range 40000 {
		// Distinct primary languages, regions, variants and private-use tags.
		seen[set.pick(fmt.Sprintf("%c%c%c-%c%c-x-v%d", 'a'+i%26, 'a'+i/26%26, 'a'+i/676%26, 'A'+i%25, 'A'+i/25%25, i), limit, limit)] = true
		seen[set.pick(fmt.Sprintf("en-x-hbot-%08x", i), limit, limit)] = true
		seen[set.pick(fmt.Sprintf("en-%c%c-%c%c", 'A'+i%26, 'A'+i/26%26, 'A'+i/676%26, 'a'+i/17576%26), limit, limit)] = true
	}
	// The two tiers, the language systems, the two-letter languages, and
	// "und".
	if len(seen) > 2*limit+hbMaxSystemLanguages+676+1 {
		t.Fatalf("%d distinct languages passed to HarfBuzz", len(seen))
	}
	for _, lang := range []string{"tr", "sr-Cyrl", "ru", "zh-Hant-TW"} {
		if got := set.pick(lang, limit, limit); got == "und" || got == "" {
			t.Errorf("language %q was refused after a flood: %q", lang, got)
		}
	}
	// Both tiers are full: the subtags that select a language system stay.
	for lang, want := range map[string]string{
		"zh-Hant-TW":         "zh-hant-tw",
		"zh-HK":              "zh-hk",
		"zh-Hans-SG-x-hbot1": "zh-hans",
		"el-polyton-GR":      "el-polyton",
		"zh-Latn-CN":         "zh",
	} {
		if got := set.pick(lang, limit, limit); got != want {
			t.Errorf("language %q after a flood = %q, want %q", lang, got, want)
		}
	}
}

func TestHBSystemLanguagesBounded(t *testing.T) {
	var set hbLanguageSet
	seen := map[string]bool{}
	subs := []string{"hant", "hans", "hk", "mo", "tw", "md", "polyton", "fonipa"}
	for i := range 200000 {
		lang := fmt.Sprintf("%c%c-%s-%s-%s", 'a'+i%26, 'a'+i/26%26, subs[i/676%8], subs[i/5408%8], subs[i/43264%8])
		seen[set.pick(lang, 0, 0)] = true
	}
	if len(seen) > hbMaxSystemLanguages+676 {
		t.Fatalf("%d distinct languages passed to HarfBuzz", len(seen))
	}
}

func TestHBEquivalentVariantsShareLanguage(t *testing.T) {
	var set hbLanguageSet
	seen := map[string]bool{}
	for i := range 5000 {
		seen[set.pick(fmt.Sprintf("tr-TR-u-x%d-a-%d", i, i), 8, 8)] = true
		seen[set.pick(fmt.Sprintf("tr-TR-%d", 1000+i%8000), 8, 8)] = true
	}
	if len(seen) != 1 {
		t.Errorf("equivalent tags gave %d languages: %v", len(seen), seen)
	}
}

func TestHBSignificantSubtagsCoverTable(t *testing.T) {
	const table = "../../harfbuzz/hb/src/hb-ot-tag-table.hh"
	b, err := os.ReadFile(table)
	if err != nil {
		t.Skip(err)
	}
	src := string(b)
	for _, m := range regexp.MustCompile(`subtag_matches \([^,]*, limit, "-([^"]*)"`).FindAllStringSubmatch(src, -1) {
		if !hbSignificantSubtags[m[1]] {
			t.Errorf("subtag %q is not in hbSignificantSubtags", m[1])
		}
	}
	// lang_matches specs are the tail of a two-letter language, then subtags.
	for _, m := range regexp.MustCompile(`lang_matches \(&lang_str\[1\], limit, "([^"]*)"`).FindAllStringSubmatch(src, -1) {
		parts := strings.Split(m[1], "-")
		for _, sub := range parts[1:] {
			if !hbSignificantSubtags[sub] {
				t.Errorf("subtag %q of %q is not in hbSignificantSubtags", sub, m[1])
			}
		}
	}
	for _, m := range regexp.MustCompile(`strcmp \(&lang_str\[1\], "([^"]*)"`).FindAllStringSubmatch(src, -1) {
		ok := false
		for w := range hbWholeTags {
			if strings.HasSuffix(w, m[1]) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("whole tag tail %q is not in hbWholeTags", m[1])
		}
	}
}
