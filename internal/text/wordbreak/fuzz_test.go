package wordbreak_test

import (
	"testing"
	"unicode"

	"github.com/tomasweigenast/pdfgen/internal/text/wordbreak"
	_ "github.com/tomasweigenast/pdfgen/seadict"
)

// FuzzSegment segments fuzzed text with the bundled Thai, Lao, Khmer and
// Burmese dictionaries, checking that breaks are increasing, strictly inside
// the examined text and never before a combining mark.
func FuzzSegment(f *testing.F) {
	for _, s := range []string{
		"สวัสดีครับประเทศไทย", "ສະບາຍດີ", "សួស្តីពិភពលោក", "မင်္ဂလာပါ",
		"ภาษาไทยabcภาษาไทย", "ๆๆๆๆฯฯ", "กัััั", "",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		text := []rune(s)
		if len(text) > 4096 {
			return
		}
		prev := 0
		for _, b := range wordbreak.Breaks(text) {
			if b <= prev || b >= len(text) || b > wordbreak.MaxRunes {
				t.Fatalf("%q: break %d after %d", s, b, prev)
			}
			if unicode.Is(unicode.M, text[b]) {
				t.Fatalf("%q: break %d before the mark %U", s, b, text[b])
			}
			prev = b
		}
	})
}
