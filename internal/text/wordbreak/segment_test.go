package wordbreak

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

const thaiWords = "ฉัน\nกิน\nข้าว\nที่\nบ้าน\nเพื่อน\nวัน\nนี้\nวันนี้\nไทย\nประเทศ\nประเทศไทย\nสวัสดี\nครับ\n"

func thaiDictionary(t testing.TB) *Dictionary {
	t.Helper()
	d, err := ParseDictionary(strings.NewReader(thaiWords))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func withThai(t testing.TB) {
	t.Helper()
	d := thaiDictionary(t)
	restore := RegisterForTest(Thai, func() (*Dictionary, error) { return d, nil })
	t.Cleanup(restore)
}

func TestBreaksSplitsThaiBetweenDictionaryWords(t *testing.T) {
	withThai(t)
	tests := []struct {
		text string
		want []int
	}{
		{"ฉันกินข้าวที่บ้านเพื่อน", []int{3, 6, 10, 13, 17}},
		{"สวัสดีครับ", []int{6}},
		{"ประเทศไทย", nil},
		{"ฉันกินข้าว ที่บ้าน", []int{3, 6, 14}},
	}
	for _, tt := range tests {
		got := Breaks([]rune(tt.text))
		if !slices.Equal(got, tt.want) {
			t.Errorf("Breaks(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestBreaksPrefersTheSplitFollowedByMoreWords(t *testing.T) {
	d := NewDictionary([]string{"กา", "กาแฟ", "แฟ", "ร้อน", "ที่"})
	restore := RegisterForTest(Thai, func() (*Dictionary, error) { return d, nil })
	defer restore()
	// "กาแฟร้อน" can be กา+แฟ+ร้อน or กาแฟ+ร้อน; both are full parses, the
	// longest first word that continues with dictionary words wins.
	got := Breaks([]rune("กาแฟร้อนที่"))
	want := []int{4, 8}
	if !slices.Equal(got, want) {
		t.Errorf("Breaks = %v, want %v", got, want)
	}
}

func TestBreaksJoinsUnknownRunsToTheirNeighbours(t *testing.T) {
	withThai(t)
	// "ซซซ" is not in the dictionary; it must not be cut character by
	// character.
	got := Breaks([]rune("ฉันซซซกิน"))
	for _, b := range got {
		if b == 4 || b == 5 {
			t.Errorf("Breaks = %v cuts inside the unknown run", got)
		}
	}
	if len(got) == 0 || got[0] != 3 {
		t.Errorf("Breaks = %v, want a first break after ฉัน", got)
	}
}

func TestBreaksNeverSeparatesAMarkFromItsBase(t *testing.T) {
	withThai(t)
	text := []rune("ฉันกินข้าวที่บ้านเพื่อนวันนี้")
	for _, b := range Breaks(text) {
		if b <= 0 || b >= len(text) {
			t.Fatalf("break %d outside the text", b)
		}
		if isMark(text[b]) {
			t.Errorf("break %d is before the mark %U", b, text[b])
		}
	}
}

func TestBreaksIgnoresTextWithoutRegisteredScripts(t *testing.T) {
	withThai(t)
	for _, s := range []string{"", "a", "hello world", "日本語のテキスト", "ກິນເຂົ້າ"} {
		if got := Breaks([]rune(s)); got != nil {
			t.Errorf("Breaks(%q) = %v, want none", s, got)
		}
	}
}

func TestBreaksLeavesShortRunsAlone(t *testing.T) {
	withThai(t)
	if got := Breaks([]rune("กิน")); got != nil {
		t.Errorf("Breaks = %v, want none", got)
	}
}

func TestBreaksStaysInsideEachRun(t *testing.T) {
	withThai(t)
	text := []rune("hello ฉันกินข้าว world ที่บ้านเพื่อน!")
	got := Breaks(text)
	for _, b := range got {
		if text[b-1] < 0xe00 || text[b] < 0xe00 {
			t.Errorf("break %d is not between two Thai characters", b)
		}
	}
	if len(got) == 0 {
		t.Fatal("no breaks")
	}
}

func TestBreaksSuffixCharactersStayWithTheirWord(t *testing.T) {
	withThai(t)
	text := []rune("ฉันกินๆข้าว")
	for _, b := range Breaks(text) {
		if text[b] == 'ๆ' {
			t.Errorf("break before MAIYAMOK at %d", b)
		}
	}
}

func TestBreaksLoadsDictionaryOnlyOnceAndOnlyWhenNeeded(t *testing.T) {
	calls := 0
	d := thaiDictionary(t)
	restore := RegisterForTest(Thai, func() (*Dictionary, error) { calls++; return d, nil })
	defer restore()
	Breaks([]rune("hello"))
	if calls != 0 {
		t.Fatalf("loader called %d times for Latin text", calls)
	}
	Breaks([]rune("ฉันกินข้าว"))
	Breaks([]rune("ฉันกินข้าว"))
	if calls != 1 {
		t.Errorf("loader called %d times, want 1", calls)
	}
}

func TestBreaksSurvivesAFailingLoader(t *testing.T) {
	restore := RegisterForTest(Thai, func() (*Dictionary, error) { return nil, errTest })
	defer restore()
	if got := Breaks([]rune("ฉันกินข้าว")); got != nil {
		t.Errorf("Breaks = %v, want none", got)
	}
}

func TestBreaksTimeIsLinearInTheLengthOfTheRun(t *testing.T) {
	withThai(t)
	unit := []rune("ฉันกินข้าวที่บ้านเพื่อนวันนี้")
	run := func(n int) time.Duration {
		text := slices.Repeat(unit, n)
		start := time.Now()
		Breaks(text)
		return time.Since(start)
	}
	run(10)
	small, large := run(2000), run(40000)
	if large > 60*small+50*time.Millisecond {
		t.Errorf("segmenting 20x more text took %v against %v", large, small)
	}
}

func TestBreaksCapsTheNumberOfExaminedCharacters(t *testing.T) {
	withThai(t)
	text := slices.Repeat([]rune("ฉัน"), MaxRunes+1000)
	got := Breaks(text)
	for _, b := range got {
		if b > MaxRunes {
			t.Fatalf("break %d beyond the cap %d", b, MaxRunes)
		}
	}
}

func TestBreaksOnAdversarialInputUseBoundedWork(t *testing.T) {
	// Every prefix of a long word is a word: the most candidates per
	// position the algorithm can see.
	var words []string
	word := strings.Repeat("ก", 200)
	for i := 1; i <= 200; i++ {
		words = append(words, word[:3*i])
	}
	d := NewDictionary(words)
	restore := RegisterForTest(Thai, func() (*Dictionary, error) { return d, nil })
	defer restore()
	start := time.Now()
	Breaks([]rune(strings.Repeat("ก", 50000)))
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("took %v", elapsed)
	}
}

func TestBreaksWarnsWhenTheTextIsTooLongToSegment(t *testing.T) {
	withThai(t)
	tooLongOnce = sync.Once{}
	capture := logging.StartCapture()
	defer capture.Close()
	text := append(slices.Repeat([]rune("ฉัน"), MaxRunes/3+1), []rune("ฉันกินข้าว")...)
	Breaks(text)
	Breaks(text)
	if got := capture.Warnings(); len(got) != 1 {
		t.Errorf("warnings = %q, want one", got)
	}
	capture2 := logging.StartCapture()
	defer capture2.Close()
	Breaks([]rune("ฉันกินข้าว"))
	if got := capture2.Warnings(); len(got) != 0 {
		t.Errorf("warnings = %q for a short text", got)
	}
}
