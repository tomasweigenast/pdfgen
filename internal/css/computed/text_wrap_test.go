package computed

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestTextWrapInitialValues(t *testing.T) {
	s := familyIn(t, NewContext(nil), "")[0]
	if s.TextWrapMode() != "wrap" || s.TextWrapStyle() != "auto" {
		t.Errorf("initial text-wrap = %s %s, want wrap auto", s.TextWrapMode(), s.TextWrapStyle())
	}
}

func TestTextWrapIsInherited(t *testing.T) {
	family := familyIn(t, NewContext(nil), "text-wrap: nowrap balance", "", "text-wrap: wrap", "text-wrap-style: pretty")
	for i, want := range [][2]props.Keyword{
		{"nowrap", "balance"}, {"nowrap", "balance"}, {"wrap", "auto"}, {"wrap", "pretty"},
	} {
		if got := [2]props.Keyword{family[i].TextWrapMode(), family[i].TextWrapStyle()}; got != want {
			t.Errorf("level %d text-wrap = %v, want %v", i, got, want)
		}
	}
}

func TestTextWrapShorthandResetsTheOtherLonghand(t *testing.T) {
	family := familyIn(t, NewContext(nil), "text-wrap: nowrap balance", "text-wrap: nowrap")
	if got := family[1].TextWrapStyle(); got != "auto" {
		t.Errorf("text-wrap-style after text-wrap: nowrap = %s, want auto", got)
	}
}

func TestTextWrapLonghandsDoNotResetEachOther(t *testing.T) {
	family := familyIn(t, NewContext(nil), "text-wrap-style: balance", "text-wrap-mode: nowrap")
	if got := family[1].TextWrapStyle(); got != "balance" {
		t.Errorf("text-wrap-style after text-wrap-mode = %s, want balance", got)
	}
	if got := family[1].TextWrapMode(); got != "nowrap" {
		t.Errorf("text-wrap-mode = %s, want nowrap", got)
	}
}

func TestWrapWhiteSpaceCombinesWhiteSpaceAndTextWrapMode(t *testing.T) {
	for _, tt := range []struct{ css, want string }{
		{"", "normal"},
		{"white-space: nowrap", "nowrap"},
		{"white-space: pre", "pre"},
		{"white-space: pre-wrap", "pre-wrap"},
		{"white-space: pre-line", "pre-line"},
		{"text-wrap-mode: nowrap", "nowrap"},
		{"white-space: pre-wrap; text-wrap-mode: nowrap", "pre"},
		{"white-space: pre-line; text-wrap-mode: nowrap", "pre-line"},
		{"white-space: nowrap; text-wrap-mode: wrap", "normal"},
		{"white-space: pre; text-wrap-mode: wrap", "pre-wrap"},
		{"text-wrap-mode: nowrap; white-space: normal", "normal"},
	} {
		s := familyIn(t, NewContext(nil), tt.css)[0]
		if got := s.WrapWhiteSpace(); got != props.Keyword(tt.want) {
			t.Errorf("%q: %s, want %s", tt.css, got, tt.want)
		}
	}
}

func TestLineBreakStyleWrapsAccordingToTextWrapMode(t *testing.T) {
	for css, want := range map[string]string{
		"text-wrap: nowrap":                        "nowrap",
		"white-space: pre; text-wrap: wrap":        "pre-wrap",
		"white-space: nowrap":                      "nowrap",
		"text-wrap: balance":                       "normal",
		"white-space: pre-wrap; text-wrap: nowrap": "pre",
	} {
		if got := lineBreakStyleOf(t, css).WhiteSpace; got != want {
			t.Errorf("%q: line break white space = %q, want %q", css, got, want)
		}
	}
}
