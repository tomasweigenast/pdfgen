package hyphen

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzHyphenate hyphenates fuzzed words in fuzzed languages, checking that
// hyphenation points are increasing and within the limits, and that every
// standard split puts the word back together.
func FuzzHyphenate(f *testing.F) {
	for _, s := range []string{"hyphenation", "Schifffahrt", "ΣΟΦΊΑ", "İstanbul", "", "a", "\xff\xfe", "tillåtelse"} {
		f.Add(s, "en", int8(2), int8(2))
	}
	f.Add("Zucker", "de-1901", int8(1), int8(1))
	f.Add("ijsland", "nl", int8(0), int8(0))
	f.Add("grammatica", "it", int8(-3), int8(40))
	f.Add("word", "xx-unknown", int8(2), int8(2))
	f.Fuzz(func(t *testing.T, word, lang string, left, right int8) {
		if utf8.RuneCountInString(word) > 256 {
			return
		}
		h, err := New(lang, int(left), int(right))
		if err != nil {
			if h != nil {
				t.Fatalf("New(%q) returns a hyphenator and %v", lang, err)
			}
			return
		}
		n := utf8.RuneCountInString(word)
		prev := -1
		for _, p := range h.Positions(word) {
			if p.Index <= prev || p.Index < int(left) || p.Index > n-int(right) {
				t.Fatalf("%q in %s: position %d after %d", word, lang, p.Index, prev)
			}
			prev = p.Index
		}
		for _, s := range h.Iterate(word) {
			if len(s.Head)+len(s.Tail) > 4*len(word)+64 {
				t.Fatalf("%q in %s: split %q %q", word, lang, s.Head, s.Tail)
			}
		}
		if utf8.ValidString(word) && !strings.ContainsAny(word, "-") {
			standard := true
			for _, p := range h.Positions(word) {
				standard = standard && p.Alt == nil
			}
			if standard {
				for _, s := range h.Iterate(word) {
					if s.Head+s.Tail != word {
						t.Fatalf("%q in %s: split %q %q", word, lang, s.Head, s.Tail)
					}
				}
				if got := strings.ReplaceAll(h.Inserted(word, "-"), "-", ""); got != word {
					t.Fatalf("%q in %s: inserted gives %q", word, lang, got)
				}
			}
		}
		_, _, _ = h.Wrap(word, n/2, "-")
	})
}
