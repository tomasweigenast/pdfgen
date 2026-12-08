package linebreak

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzSplitFirstLine breaks fuzzed text into lines with fuzzed widths and
// styles, checking that every line makes progress, that sizes are finite
// and that every index stays within the text.
func FuzzSplitFirstLine(f *testing.F) {
	f.Add("hello world, this is text", 100.0, 0.0, 0.0, uint8(0), uint8(0), int8(8))
	f.Add("a\tb\tc\nd", 30.0, 1.5, 3.0, uint8(1), uint8(1), int8(4))
	f.Add("hy\u00adphen\u00adation in\u00adside", 40.0, 0.0, 0.0, uint8(2), uint8(2), int8(8))
	f.Add("wonderful\u00a0hyphenation\u00a0everywhere", 60.0, 0.0, 0.0, uint8(3), uint8(3), int8(8))
	f.Add("\u202bשלום abc \u202cالع", 50.0, -2.0, 0.0, uint8(4), uint8(4), int8(-3))
	f.Add("a\u0301\u0301\u0301\u0301 สว\u0e31สด\u0e35คร\u0e31บ", 0.0, 0.0, 0.0, uint8(5), uint8(5), int8(0))
	f.Add(strings.Repeat("a", 300), 25.0, 0.0, 0.0, uint8(6), uint8(6), int8(2))
	f.Add("\t\n", math.Inf(1), math.NaN(), math.Inf(-1), uint8(7), uint8(7), int8(127))
	f.Add("x  y\r\nz\u2028w\u2029v", -10.0, 1e300, -1e300, uint8(8), uint8(8), int8(1))
	ctx := newTestContext(f)
	whiteSpaces := []string{"normal", "pre", "nowrap", "pre-wrap", "pre-line", "break-spaces"}
	f.Fuzz(func(t *testing.T, text string, maxWidth, letterSpacing, wordSpacing float64, mode, wrap uint8, tab int8) {
		if len(text) > 2000 {
			return
		}
		style := testStyle()
		style.WhiteSpace = whiteSpaces[int(mode)%len(whiteSpaces)]
		style.LetterSpacing = letterSpacing
		style.WordSpacing = wordSpacing
		style.WordBreak = []string{"normal", "break-all", "keep-all"}[int(wrap)%3]
		style.OverflowWrap = []string{"normal", "anywhere", "break-word"}[int(wrap/3)%3]
		style.Hyphens = []string{"manual", "auto", "none"}[int(mode/6)%3]
		style.Lang = []string{"", "en", "fr", "ca-ES", "th"}[int(mode/18)%5]
		if wrap&0x80 != 0 {
			style.Direction = "rtl"
		}
		if tab < 0 {
			style.TabSize = TabSize{Length: float64(tab) * 3, IsLength: true}
		} else {
			style.TabSize = TabSize{Spaces: int(tab)}
		}
		var w *float64
		if mode&0x80 == 0 {
			w = &maxWidth
		}
		for skip, lines := 0, 0; skip < len(text); lines++ {
			if lines > len(text)+1 {
				t.Fatalf("more lines than bytes")
			}
			rest := text[skip:]
			r := SplitFirstLine(ctx, rest, style, w, 0, lines == 0, wrap&0x40 != 0)
			for _, v := range []float64{r.Width, r.Height, r.Baseline} {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatalf("line %d of %q: size %v %v %v", lines, rest, r.Width, r.Height, r.Baseline)
				}
			}
			if r.Length < 0 || r.Length > len(rest) {
				t.Fatalf("line %d of %q: length %d", lines, rest, r.Length)
			}
			if r.ResumeIndex < 0 {
				break
			}
			if r.ResumeIndex == 0 || r.ResumeIndex > len(rest) {
				t.Fatalf("line %d of %q: resume index %d", lines, rest, r.ResumeIndex)
			}
			if utf8.ValidString(rest) && !utf8.ValidString(rest[r.ResumeIndex:]) {
				t.Fatalf("line %d of %q: resume index %d inside a character", lines, rest, r.ResumeIndex)
			}
			r.Layout.Reactivate(style)
			_ = r.Layout.FirstLine()
			skip += r.ResumeIndex
		}
	})
}
