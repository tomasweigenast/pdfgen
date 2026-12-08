package wordbreak

import (
	"slices"
	"strings"
	"testing"
)

func utf16Text(s string) []uint16 {
	var out []uint16
	for _, r := range s {
		out = append(out, uint16(r))
	}
	return out
}

func TestDictionaryPrefixes(t *testing.T) {
	d := NewDictionary([]string{"กิน", "กินข้าว", "ก", "ข้าว", "กา", "กิ"})
	tests := []struct {
		text       string
		wantLens   []int
		wantPrefix int
	}{
		{"กินข้าวที่บ้าน", []int{1, 2, 3, 7}, 7},
		{"กินที่", []int{1, 2, 3}, 3},
		{"กาแฟ", []int{1, 2}, 2},
		{"ขข", nil, 1},
		{"ที่", nil, 0},
		{"", nil, 0},
	}
	for _, tt := range tests {
		lens, prefix := d.prefixes(utf16Text(tt.text), nil)
		if !slices.Equal(lens, tt.wantLens) || prefix != tt.wantPrefix {
			t.Errorf("prefixes(%q) = %v, %d; want %v, %d", tt.text, lens, prefix, tt.wantLens, tt.wantPrefix)
		}
	}
}

func TestDictionaryIgnoresDuplicatesAndBlankWords(t *testing.T) {
	d := NewDictionary([]string{"กิน", "", "กิน", " ", "ข้าว"})
	if got := d.Len(); got != 2 {
		t.Fatalf("Len() = %d, want 2", got)
	}
}

func TestParseDictionarySkipsCommentsAndBOM(t *testing.T) {
	src := "\ufeff# comment\n  # another\nกิน\r\nข้าว\n\n"
	d, err := ParseDictionary(strings.NewReader(src))
	if err != nil {
		t.Fatalf("ParseDictionary: %v", err)
	}
	if got := d.Len(); got != 2 {
		t.Fatalf("Len() = %d, want 2", got)
	}
	if lens, _ := d.prefixes(utf16Text("กินข้าว"), nil); !slices.Equal(lens, []int{3}) {
		t.Errorf("prefixes = %v, want [3]", lens)
	}
}

func TestDictionaryNeverMatchesCharactersOutsideTheBasicPlane(t *testing.T) {
	d := NewDictionary([]string{"ก", "ก\U0001F600"})
	if got := d.Len(); got != 1 {
		t.Fatalf("Len() = %d, want 1 (words outside the BMP are dropped)", got)
	}
}

func TestPrefixesCandidatesKeepTheLongestWords(t *testing.T) {
	var words []string
	for i := 1; i <= 30; i++ {
		words = append(words, strings.Repeat("ก", i))
	}
	restore := RegisterForTest(Thai, func() (*Dictionary, error) { return NewDictionary(words), nil })
	defer restore()
	s := &segmenter{dict: dictionaryOf(Thai), units: utf16Text(strings.Repeat("ก", 40))}
	lens, _ := s.candidates(nil, 0)
	if len(lens) != maxCandidates || lens[len(lens)-1] != 30 || lens[0] != 11 {
		t.Errorf("candidates = %v, want the %d longest words", lens, maxCandidates)
	}
}
