package transform

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzTransform applies every text-transform to fuzzed text in the
// languages with tailorings, checking that the result is valid UTF-8 when
// the input is, that it does not grow out of proportion and that the
// transforms keep what they must.
func FuzzTransform(f *testing.F) {
	for _, s := range []string{"hello world", "ijsland ijs", "İstanbul ıi", "άυλος όι", "ΣΑΣ Σ", "ÌÍĨ", "ǆ ǈ ß ﬀ", "a\u0301 b", "\xff\xfe x", ""} {
		f.Add(s, uint8(0))
	}
	langs := []string{"", "en", "tr", "az", "el", "lt", "nl"}
	f.Fuzz(func(t *testing.T, text string, l uint8) {
		lang := langs[int(l)%len(langs)]
		for _, fn := range []string{"uppercase", "lowercase", "capitalize", "full-width"} {
			out, ok := Transform(fn, text, lang)
			if !ok {
				t.Fatalf("%s not supported", fn)
			}
			if utf8.ValidString(text) && !utf8.ValidString(out) {
				t.Fatalf("%s(%q, %s) = %q: invalid UTF-8", fn, text, lang, out)
			}
			// Full case mappings expand a character to at most three, of
			// at most four bytes each.
			if len(out) > 12*len(text)+12 {
				t.Fatalf("%s(%q, %s): %d bytes from %d", fn, text, lang, len(out), len(text))
			}
			if fn == "full-width" && utf8.RuneCountInString(out) != utf8.RuneCountInString(text) {
				t.Fatalf("full-width(%q) = %q changes the character count", text, out)
			}
		}
		if p := FirstLetter(text); !strings.HasPrefix(text, p) {
			t.Fatalf("FirstLetter(%q) = %q", text, p)
		}
	})
}
