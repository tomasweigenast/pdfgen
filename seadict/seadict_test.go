package seadict

import (
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/text/wordbreak"
)

func TestEmbeddedDictionariesLoad(t *testing.T) {
	tests := []struct {
		file     string
		minWords int
		word     string
	}{
		{"data/thai.dict.gz", 20000, "ประเทศ"},
		{"data/lao.dict.gz", 20000, "ປະເທດ"},
		{"data/khmer.dict.gz", 50000, "ប្រទេស"},
		{"data/burmese.dict.gz", 30000, "နိုင်ငံ"},
	}
	for _, tt := range tests {
		d, err := load(tt.file)
		if err != nil {
			t.Fatalf("%s: %v", tt.file, err)
		}
		if d.Len() < tt.minWords {
			t.Errorf("%s has %d words, want at least %d", tt.file, d.Len(), tt.minWords)
		}
		// The word is in the list: segmenting it alone with a neighbour
		// that is not a word must keep it whole.
		r := []rune(tt.word)
		if got := wordbreak.Breaks(append(slices.Clone(r), r...)); len(got) == 0 || got[0] != len(r) {
			t.Errorf("%s: %q repeated is broken at %v, want after the first word", tt.file, tt.word, got)
		}
	}
}

func TestDecodeFrontCodedWords(t *testing.T) {
	data := []byte("\x00abc\x00\x02xy\x00\x03z\x00")
	got, err := decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"abc", "abxy", "abxz"}; !slices.Equal(got, want) {
		t.Errorf("decode = %q, want %q", got, want)
	}
}

func TestDecodeRejectsCorruptData(t *testing.T) {
	for _, data := range [][]byte{
		[]byte("\x00abc"),            // no terminator
		[]byte("\x05abc\x00"),        // shares more than the previous word has
		[]byte("\x00ab\x00\x09\x00"), // same
	} {
		if _, err := decode(data); err == nil {
			t.Errorf("decode(%q) succeeded", data)
		}
	}
}

func BenchmarkLoadDictionary(b *testing.B) {
	for _, file := range []string{"data/thai.dict.gz", "data/khmer.dict.gz"} {
		b.Run(file, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := load(file); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkBreaksThai(b *testing.B) {
	text := slices.Repeat([]rune("ฉันกินข้าวที่บ้านเพื่อนวันนี้"), 100)
	wordbreak.Breaks(text)
	b.ReportAllocs()
	for b.Loop() {
		wordbreak.Breaks(text)
	}
}
