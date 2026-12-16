package linebreak

import (
	"testing"
	"unicode"

	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
)

// The fast paths must agree with the generic classifiers for every rune.
func TestFastClassifiersMatchGeneric(t *testing.T) {
	for r := rune(-1); r <= unicode.MaxRune+1; r++ {
		if got, want := scriptOf(r), language.LookupScript(r); got != want {
			t.Fatalf("scriptOf(%#x) = %v, want %v", r, got, want)
		}
		if got, want := considerAsSpace(r), considerAsSpaceSlow(r); got != want {
			t.Fatalf("considerAsSpace(%#x) = %v, want %v", r, got, want)
		}
		if got, want := isNumericLineBreak(r), unicode.Is(unicode.Nd, r) && !(r >= 0xff10 && r <= 0xff19); got != want {
			t.Fatalf("isNumericLineBreak(%#x) = %v, want %v", r, got, want)
		}
	}
}

func TestWordStartsAndEndsMatchesGenericClasses(t *testing.T) {
	letters := []*unicode.RangeTable{unicode.Ll, unicode.Lm, unicode.Lo, unicode.Lt, unicode.Lu}
	numbers := []*unicode.RangeTable{unicode.Nd, unicode.Nl, unicode.No}
	marks := []*unicode.RangeTable{unicode.Mc, unicode.Me, unicode.Mn, unicode.Cf}
	// Every ASCII rune must be a letter, a number or neither exactly as the
	// tables say, with no mark among them.
	for r := rune(0); r < 0x80; r++ {
		isLetter := r|0x20 >= 'a' && r|0x20 <= 'z'
		isNumber := r >= '0' && r <= '9'
		if isLetter != unicode.In(r, letters...) || isNumber != unicode.In(r, numbers...) || unicode.In(r, marks...) {
			t.Fatalf("ASCII fast path disagrees at %#x", r)
		}
	}
}
