package linebreak

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// textBeforeBreakOfAll is textBeforeBreak reading the whole text.
func textBeforeBreakOfAll(text, lang string) []rune {
	runes := []rune(text)
	if bp := nextBreakPointInText(runes, lang); bp > 0 {
		return runes[:bp]
	}
	return runes
}

func TestTextBeforeBreak(t *testing.T) {
	pieces := []string{
		"a", "word", "wonderfully", " ", "  ", "-", "\u00ad", "\u00a0", "\u200b", "1", "2.5", "$", "%", "(", ")",
		"\"", "\u00ab", "\u00bb", ",", ".", "!", "?", "/", "\u0301", "\u0308", "\u65e5\u672c", "\u8a9e", "\u3002",
		"\u3001", "\U0001F600", "\u200d", "\U0001F1E6", "\U0001F1EB", "\u0e44\u0e17\u0e22", "\u05e2\u05d1\u05e8",
		"l\u00b7l", "\t", "\n", "\u3000", "\u2060",
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		var b strings.Builder
		for range rng.IntN(120) {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		text := b.String()
		for _, lang := range []string{"en", "ca-ES"} {
			if got, want := textBeforeBreak(text, lang), textBeforeBreakOfAll(text, lang); !slices.Equal(got, want) {
				t.Fatalf("textBeforeBreak(%q, %q) = %q, want %q", text, lang, string(got), string(want))
			}
		}
	}
	long := strings.Repeat("x", 300) + " " + strings.Repeat("y", 10)
	if got, want := textBeforeBreak(long, "en"), textBeforeBreakOfAll(long, "en"); !slices.Equal(got, want) {
		t.Fatalf("long word: got %d characters, want %d", len(got), len(want))
	}
}

// The text after a line is the rest of the paragraph: reading only up to
// its first break keeps the hyphenation of each line independent of the
// length of the paragraph.
func TestTextBeforeBreakReadsUpToTheBreak(t *testing.T) {
	short := strings.Repeat("wonderfully ", 100)
	long := strings.Repeat("wonderfully ", 100000)
	allocs := func(text string) float64 {
		return testing.AllocsPerRun(5, func() { textBeforeBreak(text, "en") })
	}
	if a, b := allocs(short), allocs(long); a != b {
		t.Fatalf("allocations grow with the text: %v for %d bytes, %v for %d bytes", a, len(short), b, len(long))
	}
}

// softHyphenAttemptsOfAll is softHyphenAttempts without a limit.
func softHyphenAttemptsOfAll(text string) []string {
	var attempts []string
	runes := []rune(text)
	for i := len(runes) - 1; i >= 0; i-- {
		if runes[i] == '\u00ad' {
			attempts = append(attempts, string(runes[:i+1]))
		}
	}
	return attempts
}

func TestSoftHyphenAttempts(t *testing.T) {
	for _, text := range []string{"", "word", "\u00ad", "won\u00adder\u00adful\u00adly", "a\u00ad b\u00ad\u00adc d\u00e9\u00adj\u00e0"} {
		if got, want := softHyphenAttempts(text), softHyphenAttemptsOfAll(text); !slices.Equal(got, want) {
			t.Errorf("softHyphenAttempts(%q) = %q, want %q", text, got, want)
		}
	}
	long := strings.Repeat("won\u00adder\u00adful\u00adly ", 100)
	got, all := softHyphenAttempts(long), softHyphenAttemptsOfAll(long)
	if want := all[len(all)-maxSoftHyphenAttempts:]; !slices.Equal(got, want) {
		t.Fatalf("got %d attempts, want the %d shortest of %d", len(got), maxSoftHyphenAttempts, len(all))
	}
}
