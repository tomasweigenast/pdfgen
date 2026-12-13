package props

import "testing"

func TestLengthIntrinsicSizeKeywords(t *testing.T) {
	for _, tt := range []struct {
		keyword   string
		intrinsic bool
		autoSize  bool
	}{
		{"auto", false, true},
		{"min-content", true, true},
		{"max-content", true, true},
		{"fit-content", true, true},
		{"fit-content()", true, true},
		{"none", false, false},
		{"normal", false, false},
		{"", false, false},
	} {
		l := LengthKeyword(Keyword(tt.keyword))
		if got := l.IsIntrinsicSize(); got != tt.intrinsic {
			t.Errorf("%q: IsIntrinsicSize() = %t, want %t", tt.keyword, got, tt.intrinsic)
		}
		if got := l.IsAutoSize(); got != tt.autoSize {
			t.Errorf("%q: IsAutoSize() = %t, want %t", tt.keyword, got, tt.autoSize)
		}
		if got := l.IsAuto(); got != (tt.keyword == "auto") {
			t.Errorf("%q: IsAuto() = %t", tt.keyword, got)
		}
	}

	for _, l := range []Length{
		Px(10),
		{Dimension: Dimension{Value: 50, Unit: "%"}},
		{Dimension: Dimension{Value: 2, Unit: "em"}},
		LengthNumber(1),
	} {
		if l.IsIntrinsicSize() || l.IsAutoSize() {
			t.Errorf("%+v: want a plain size, not an intrinsic or auto size", l)
		}
	}
}

func TestLengthFitContentArgument(t *testing.T) {
	arg := Px(40)
	l := arg
	l.Keyword = "fit-content()"
	if got := l.FitContentArgument(); got != arg {
		t.Errorf("FitContentArgument() = %+v, want %+v", got, arg)
	}
	if l.Keyword != "fit-content()" {
		t.Errorf("FitContentArgument() changed the receiver: %+v", l)
	}
}
