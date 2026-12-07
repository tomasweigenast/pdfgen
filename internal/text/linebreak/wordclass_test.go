package linebreak

import "testing"

func TestWordBreakClassesOfCommonCharacters(t *testing.T) {
	for r := rune(0); r < 0x800; r++ {
		for prev := wbOther; prev <= wbWSegSpace; prev++ {
			if got, want := wordBreakClassOf(r, prev), classifyWordBreak(r, prev); got != want {
				t.Fatalf("%U after %d: class %d, want %d", r, prev, got, want)
			}
		}
	}
}

func TestWhiteCommonCharacters(t *testing.T) {
	for r := rune(0); r < 0x800; r++ {
		if got, want := isWhite(r), classifyWhite(r); got != want {
			t.Fatalf("%U: white %v, want %v", r, got, want)
		}
	}
}

func BenchmarkWordBreakClass(b *testing.B) {
	text := []rune("The quick brown fox, jumps over 12.5 lazy dogs: café naïve.")
	for b.Loop() {
		prev := wbOther
		for _, r := range text {
			prev = wordBreakClassOf(r, prev)
		}
	}
}
