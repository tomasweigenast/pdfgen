package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// referenceLineWidths measures the lines of a text as every measure did
// before the widths of a text were taken in one pass: splitting its first
// line over and over.
func referenceLineWidths(ctx *Context, text string, style *linebreak.Style, justification float64, lineStart, minimum bool) []float64 {
	var maxWidth *float64
	if minimum {
		maxWidth = new(float64)
	}
	var widths []float64
	for resume := 0; ; {
		split := linebreak.SplitFirstLine(ctx.Text, text[resume:], style, maxWidth, justification, lineStart, true)
		widths = append(widths, split.Width)
		if split.ResumeIndex < 0 {
			return widths
		}
		resume += split.ResumeIndex
	}
}

type intrinsicCounts struct{ texts, fast int }

func checkIntrinsicWidths(t *testing.T, ctx *Context, counts *intrinsicCounts, text string, style *linebreak.Style, justification float64) {
	t.Helper()
	for _, lineStart := range []bool{true, false} {
		for _, minimum := range []bool{true, false} {
			if lineStart && strings.HasPrefix(text, " ") {
				continue
			}
			want := referenceLineWidths(ctx, text, style, justification, lineStart, minimum)
			got := ctx.textLineWidths(text, style, justification, lineStart, minimum, false)
			if !slicesEqual(got.widths, want) {
				t.Errorf("text %q (line start %v, minimum %v): widths %v, want %v", text, lineStart, minimum, got.widths, want)
			}
			if _, ok := ctx.intrinsicTextLines(text, style, justification, minimum, false); ok {
				counts.fast++
			}
			counts.texts++
		}
	}
}

func slicesEqual(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func checkDocumentIntrinsicWidths(t *testing.T, source string, counts *intrinsicCounts) {
	t.Helper()
	body := parseBoxes(t, source, "body")[0]
	var ctx *Context
	seen := map[string]bool{}
	for box := range boxes.Descendants(body, false) {
		text, ok := box.(*boxes.TextBox)
		if !ok || text.Text == "" {
			continue
		}
		if ctx == nil {
			ctx = &Context{Text: linebreak.NewContext(text.Style.Context().FontConfig)}
		}
		style := text.Style.LineBreakStyle()
		key := text.Text + "\x00" + string(text.Style.Lang())
		if seen[key] && len(seen) < 4000 {
			continue
		}
		seen[key] = true
		checkIntrinsicWidths(t, ctx, counts, text.Text, style, text.JustificationSpacing)
	}
}

// The widths of a text measured in one pass are those of splitting its
// lines one by one, for the documents of the repository and for texts
// that stress each way a line can break.
func TestIntrinsicTextWidthsMatchSplittingLines(t *testing.T) {
	var counts intrinsicCounts
	root := testutil.ModuleRoot(t)
	for _, pattern := range []string{"bench/*.html", "samples/*/*.html", "text-pipeline/*.html", "perfgolden/docs/*.html"} {
		paths, _ := filepath.Glob(filepath.Join(root, "testdata", pattern))
		for _, path := range paths {
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Run(filepath.Base(path), func(t *testing.T) { checkDocumentIntrinsicWidths(t, string(source), &counts) })
		}
	}
	const words = "Lorem ipsum dolor sit amet, consectetur-adipiscing elit; sed do eiusmod tempor. "
	styles := []string{
		"", "letter-spacing: 2px", "word-spacing: 5px", "letter-spacing: 1px; word-spacing: 3px",
		"hyphens: auto", "hyphens: manual", "overflow-wrap: break-word", "overflow-wrap: anywhere",
		"word-break: break-all", "word-break: keep-all", "white-space: nowrap", "white-space: pre",
		"white-space: pre-wrap", "white-space: pre-line", "text-indent: 10px", "direction: rtl",
		"font-family: serif; font-size: 20px", "font-family: monospace", "writing-mode: vertical-rl",
		"font-variant-ligatures: none", "font-kerning: none", "tab-size: 4",
	}
	texts := []string{
		words, "word", "a b", "  leading and trailing  ", "trailing ", "x",
		"日本語のテキストを分割する、これは長い文です。English 混在 text 中文字符。",
		"well-known state-of-the-art self-contained", "non breaking space and normal",
		"https://example.com/a/b/c?d=e&f=g#h see www.example.org/path/to/file.html",
		"tab\tseparated\tvalues", "line\nbreak and\r\nother", "soft\u00adhyphen\u00adated words",
		"zero\u200bwidth\u200bspace", "שלום עולם זה טקסט בעברית with English inside",
		"مرحبا بالعالم هذا نص عربي and 123 numbers", "fi ffi fl office affluent waffle",
		"emoji 😀 text 👍🏽 and 👨‍👩‍👧 family", "é combining maŕks", "Über größte Straße Donaudampfschifffahrtsgesellschaft",
		"A very long unbreakable string: " + strings.Repeat("abcdefghij", 12),
		"(parenthesised) “quoted” text — dash… and 100% $5.00 U.S.A.", " ", "   ", "", "..", "a  b   c",
	}
	for _, style := range styles {
		for _, text := range texts {
			source := `<html lang=en><body style="font: 16px/1.2 sans-serif"><p style="` + style + `">` + strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(text) + `</p></body></html>`
			t.Run(style, func(t *testing.T) {
				for box := range boxes.Descendants(parseBoxes(t, source, "p")[0], false) {
					if tb, ok := box.(*boxes.TextBox); ok {
						ctx := &Context{Text: linebreak.NewContext(tb.Style.Context().FontConfig)}
						checkIntrinsicWidths(t, ctx, &counts, tb.Text, tb.Style.LineBreakStyle(), 0)
						checkIntrinsicWidths(t, ctx, &counts, tb.Text, tb.Style.LineBreakStyle(), 1.5)
					}
				}
			})
		}
	}
	if counts.fast == 0 || counts.texts == 0 {
		t.Fatalf("no text was measured in one pass: %+v", counts)
	}
	t.Logf("%d of %d measures in one pass", counts.fast, counts.texts)
}
