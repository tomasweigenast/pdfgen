package linebreak

import (
	"slices"
	"testing"

	_ "github.com/tomasweigenast/pdfgen/seadict"
)

// breaksOf returns the character offsets, inside text, where a line may be
// broken.
func breaksOf(text, lang string) []int {
	runes := []rune(text)
	var out []int
	for i, a := range textLogAttrs(runes, lang) {
		if i > 0 && i < len(runes) && a.lineBreak {
			out = append(out, i)
		}
	}
	return out
}

func TestThaiBreaksBetweenDictionaryWords(t *testing.T) {
	tests := []struct {
		text string
		want []int
	}{
		{"ฉันกินข้าวที่บ้านเพื่อนวันนี้", []int{3, 6, 10, 13, 17, 23, 26}},
		{"สวัสดีครับยินดีต้อนรับ", []int{6, 10, 15}},
		{"ภาษาไทยเป็นภาษาราชการ", []int{4, 7, 11, 15}},
		{"การประชุมจะจัดขึ้นในวันนี้", []int{3, 9, 11, 14, 18, 20, 23}},
		{"เด็กๆชอบเล่นกีฬาในสวนสาธารณะ", []int{5, 8, 12, 16, 18, 21}},
		{"เขาไปโรงเรียนทุกวันตอนเช้า", []int{3, 5, 13, 16, 19, 22}},
		{"แม่ทำอาหารอร่อยมากสำหรับครอบครัว", []int{3, 5, 10, 15, 18, 24}},
		{"วันนี้อากาศดีมากเราไปเที่ยวทะเลกัน", []int{3, 6, 11, 13, 16, 19, 21, 27, 31}},
		{"รัฐบาลประกาศนโยบายใหม่เกี่ยวกับการศึกษา", []int{6, 12, 18, 22, 28, 31, 34}},
		{"ผู้ใช้สามารถเลือกภาษาที่ต้องการได้", []int{3, 6, 12, 17, 21, 24, 31}},
		{"เอกสารฉบับนี้สร้างขึ้นโดยอัตโนมัติ", []int{6, 10, 13, 18, 22, 25}},
		{"ตารางแสดงข้อมูลยอดขายรายเดือน", []int{5, 9, 15, 18, 21, 24}},
		{"ขอบคุณที่ใช้บริการของเรา", []int{6, 9, 12, 18, 21}},
	}
	for _, lang := range []string{"th", "", "en"} {
		for _, tt := range tests {
			if got := breaksOf(tt.text, lang); !slices.Equal(got, tt.want) {
				t.Errorf("lang %q: breaks of %q = %v, want %v", lang, tt.text, got, tt.want)
			}
		}
	}
}

func TestThaiWordsAreDelimitedByTheDictionaryBreaks(t *testing.T) {
	text := []rune("สวัสดีครับยินดีต้อนรับสู่")
	attrs := textLogAttrs(text, "th")
	var starts, ends []int
	for i, a := range attrs {
		if a.wordStart {
			starts = append(starts, i)
		}
		if a.wordEnd {
			ends = append(ends, i)
		}
	}
	if want := []int{0, 6, 10, 15, 22}; !slices.Equal(starts, want) {
		t.Errorf("word starts = %v, want %v", starts, want)
	}
	if want := []int{6, 10, 15, 22, 25}; !slices.Equal(ends, want) {
		t.Errorf("word ends = %v, want %v", ends, want)
	}
	for _, i := range []int{6, 10, 15, 22} {
		if !attrs[i].wordBoundary {
			t.Errorf("position %d is not a word boundary", i)
		}
	}
}

func TestThaiNextBreakPointAndWordBoundaries(t *testing.T) {
	const text = "ฉันกินข้าว"
	if !CanBreakText(text, "th") {
		t.Error("CanBreakText = false")
	}
	if got, ok := NextBreakPoint(text, "th"); !ok || got != byteOffset(text, 3) {
		t.Errorf("NextBreakPoint = %d, %v", got, ok)
	}
	if s, e, ok := NextWordBoundaries(text, "th"); !ok || s != byteOffset(text, 2) || e != byteOffset(text, 3) {
		t.Errorf("NextWordBoundaries = %d, %d, %v", s, e, ok)
	}
	if got, ok := LastWordEnd(text, "th"); !ok || got != byteOffset(text, 6) {
		t.Errorf("LastWordEnd = %d, %v", got, ok)
	}
}

func TestLaoKhmerAndBurmeseBreakBetweenDictionaryWords(t *testing.T) {
	tests := []struct {
		name, text string
		want       []int
	}{
		{"lao", "ພາສາລາວເປັນພາສາທາງການຂອງປະເທດລາວ", []int{4, 7, 11, 15, 21, 24, 29}},
		{"lao", "ຂ້ອຍກິນເຂົ້າຢູ່ເຮືອນໝູ່ມື້ນີ້", []int{4, 12, 15, 20, 23}},
		{"khmer", "ខ្ញុំញ៉ាំបាយនៅផ្ទះមិត្តភក្តិថ្ងៃនេះ", []int{5, 12, 18, 28}},
		{"khmer", "ភាសាខ្មែរជាភាសាផ្លូវការរបស់ប្រទេសកម្ពុជា", []int{9, 11, 23, 27, 33}},
		{"burmese", "ကျွန်တော်ဒီနေ့သူငယ်ချင်းအိမ်မှာထမင်းစားတယ်", []int{9, 11, 14, 24, 28, 31, 39}},
	}
	for _, tt := range tests {
		if got := breaksOf(tt.text, ""); !slices.Equal(got, tt.want) {
			t.Errorf("%s: breaks of %q = %v, want %v", tt.name, tt.text, got, tt.want)
		}
	}
}

func TestDictionaryBreaksKeepTheBreaksAroundOtherText(t *testing.T) {
	const text = "Hello ฉันกินข้าว world"
	got := breaksOf(text, "th")
	want := []int{6, 9, 12, 17}
	if !slices.Equal(got, want) {
		t.Errorf("breaks of %q = %v, want %v", text, got, want)
	}
}

func TestSplitFirstLineBreaksThaiBetweenWords(t *testing.T) {
	ctx := newTestContext(t)
	style := testStyle()
	const text = "ฉันกินข้าวที่บ้านเพื่อนวันนี้"
	// The test font is one em wide: 8 characters fit in 128px, and the
	// last word that does is "กิน", ending at the 6th character.
	r := SplitFirstLine(ctx, text, style, width(8*16), 0, true, false)
	want := byteOffset(text, 6)
	if r.ResumeIndex != want {
		t.Errorf("ResumeIndex = %d, want %d", r.ResumeIndex, want)
	}
}

func TestEveryThaiDictionaryBreakIsAWordBoundaryStartAndEnd(t *testing.T) {
	text := []rune("ฉันกินข้าวที่บ้านเพื่อนวันนี้")
	attrs := textLogAttrs(text, "th")
	for _, i := range breaksOf(string(text), "th") {
		a := attrs[i]
		if !a.wordBoundary || !a.wordStart || !a.wordEnd {
			t.Errorf("break %d: boundary=%v start=%v end=%v", i, a.wordBoundary, a.wordStart, a.wordEnd)
		}
	}
}

func TestLatinTextGetsNoDictionaryBreaksInsideWords(t *testing.T) {
	const text = "Internationalization works"
	if got, want := breaksOf(text, "en"), []int{21}; !slices.Equal(got, want) {
		t.Errorf("breaks of %q = %v, want %v", text, got, want)
	}
	attrs := textLogAttrs([]rune(text), "en")
	for i := 1; i < 20; i++ {
		if attrs[i].wordBoundary || attrs[i].wordStart || attrs[i].wordEnd {
			t.Errorf("position %d inside a Latin word is marked as a word edge", i)
		}
	}
}

func TestInvalidThaiInputDoesNotPanic(t *testing.T) {
	for _, text := range []string{"ๆๆๆๆๆ", "ััั", "ก\u0000ข", "�กข"} {
		_ = breaksOf(text, "th")
	}
}

func TestDictionaryBreaksStopAtDigitsAndPunctuation(t *testing.T) {
	tests := []struct {
		name, text string
		want       []int
	}{
		{"thai currency sign", "ภาษาไทยเป็นภาษาราชการ฿100", []int{4, 7, 11, 15}},
		{"thai digits", "ภาษาไทยเป็นภาษาราชการ๑๒๓", []int{4, 7, 11, 15}},
		{"lao digits", "ພາສາລາວເປັນພາສາທາງການ໑໒໓", []int{4, 7, 11, 15}},
		{"khmer full stop", "ភាសាខ្មែរជាភាសាផ្លូវការ។", []int{9, 11}},
		{"burmese full stop", "ကျွန်တော်ဒီနေ့သူငယ်ချင်းအိမ်မှာထမင်းစားတယ်။", []int{9, 11, 14, 24, 28, 31, 39}},
	}
	for _, tt := range tests {
		got := breaksOf(tt.text, "")
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: breaks of %q = %v, want %v", tt.name, tt.text, got, tt.want)
		}
	}
}
