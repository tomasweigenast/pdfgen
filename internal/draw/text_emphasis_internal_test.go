package draw

import "testing"

func TestHasEmphasis(t *testing.T) {
	tests := map[string]bool{
		"a":            true,
		"中":            true,
		" ":            false,
		"\u00a0":       false,
		"\t":           false,
		",":            false,
		"!":            false,
		"\u200b":       false,
		"#":            true,
		"%":            true,
		"&":            true,
		"@":            true,
		"§":            true,
		"¶":            true,
		"\uff03":       true, // fullwidth number sign decomposes to #
		" \u0301":      true, // a separator that combines with a mark
		"\u00a0\u0301": true,
		"":             false,
	}
	for text, want := range tests {
		if got := hasEmphasis(text); got != want {
			t.Errorf("hasEmphasis(%q) = %v, want %v", text, got, want)
		}
	}
}
