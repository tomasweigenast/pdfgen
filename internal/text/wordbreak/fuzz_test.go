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
		"สว\u0e31สด\u0e35คร\u0e31บประเทศไทย", "ສະບາຍດ\u0eb5", "ស\u17bdស\u17d2ត\u17b8ព\u17b7ភពលោក", "မင\u103a\u1039ဂလာပါ",
		"ภาษาไทยabcภาษาไทย", "ๆๆๆๆฯฯ", "ก\u0e31\u0e31\u0e31\u0e31", "",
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
