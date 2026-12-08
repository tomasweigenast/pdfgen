package linebreak

import (
	"strings"
	"testing"
)

// runeAtOfRunes is runeAt written on the decoded characters of text.
func runeAtOfRunes(text string, i int) rune {
	runes := []rune(text)
	switch {
	case len(runes) == 0:
		return 0
	case i <= 0:
		return runes[len(runes)-1]
	case i >= len(runes):
		return 0
	}
	return runes[i]
}

func TestRuneAt(t *testing.T) {
	for _, text := range []string{"", "a", "ab c", "héllo wörld", "\U0001F600 x", "a\xffb\xc3", "\xe2\x82"} {
		for i := -2; i <= len(text)+1; i++ {
			if got, want := runeAt(text, i), runeAtOfRunes(text, i); got != want {
				t.Errorf("runeAt(%q, %d) = %q, want %q", text, i, got, want)
			}
		}
	}
}

// Splitting a long text line after line reads the character after each
// break: reading the whole rest of the text for it made the splitting
// quadratic.
func TestRuneAtReadsUpToTheCharacter(t *testing.T) {
	text := strings.Repeat("word ", 1<<16)
	if allocs := testing.AllocsPerRun(10, func() { runeAt(text, 4) }); allocs != 0 {
		t.Fatalf("runeAt allocates %v times", allocs)
	}
}
