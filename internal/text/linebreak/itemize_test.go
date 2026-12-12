package linebreak

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/bidi"
)

func TestItemizeReusesBidiAcrossParagraphs(t *testing.T) {
	for _, rtlFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("rtl-first=%t", rtlFirst), func(t *testing.T) {
			t.Parallel()
			ctx := newTestContext(t)
			boundary := strings.Repeat("aא", 1024)
			brackets := "אב (ab [גד]) xyz"
			isolates := "ab \u2066cd\u2069 \u2067אב\u2069 \u2068גד\u2069 ef"
			for i, text := range []string{
				brackets,
				boundary,
				boundary + "א",
				isolates,
				strings.Repeat("(א)a", 4096),
				"abc",
				boundary + "a",
				brackets,
				isolates,
				"אב\u0085גד",
			} {
				rtl := (i%2 == 0) == rtlFirst
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					checkItemBidiLevels(t, ctx, text, rtl)
				})
			}
		})
	}
}

func TestItemizeLimitsRetainedBidiScratch(t *testing.T) {
	ctx := newTestContext(t)
	small := strings.Repeat("aא", 1024)
	checkItemBidiLevels(t, ctx, small, false)

	var want bidi.Paragraph
	want.Segment([]rune(small), bidi.LeftToRight)
	if !reflect.DeepEqual(ctx.bidiParagraph, want) {
		t.Fatal("a 2048-rune paragraph did not use context scratch")
	}
	before := ctx.bidiParagraph

	for _, large := range []string{small + "א", strings.Repeat("(א)a", 16384)} {
		checkItemBidiLevels(t, ctx, large, true)
		if !reflect.DeepEqual(ctx.bidiParagraph, want) {
			t.Fatal("a large paragraph modified the context scratch")
		}
		checkBidiScratchCapacities(t, &ctx.bidiParagraph, &before)
	}
	checkItemBidiLevels(t, ctx, "א a", true)
	if reflect.DeepEqual(ctx.bidiParagraph, want) {
		t.Fatal("a small paragraph after a large one did not reuse the context scratch")
	}
	checkBidiScratchCapacities(t, &ctx.bidiParagraph, &before)
}

func checkBidiScratchCapacities(t *testing.T, got, before *bidi.Paragraph) {
	t.Helper()
	// Compare capacities even when segmentation restores the original lengths
	// and contents. All scratch slices in Paragraph are direct fields.
	current := reflect.ValueOf(got).Elem()
	previous := reflect.ValueOf(before).Elem()
	for i := range current.NumField() {
		field := current.Field(i)
		if field.Kind() == reflect.Slice && field.Cap() != previous.Field(i).Cap() {
			t.Errorf(
				"bidi scratch %s capacity changed from %d to %d",
				current.Type().Field(i).Name,
				previous.Field(i).Cap(),
				field.Cap(),
			)
		}
	}
}

func checkItemBidiLevels(t *testing.T, ctx *Context, text string, rtl bool) {
	t.Helper()
	style := testStyle()
	dir := bidi.LeftToRight
	if rtl {
		style.Direction = "rtl"
		dir = bidi.RightToLeft
	}
	layout := layoutOf(t, ctx, style, text, -1)
	var fresh bidi.Paragraph
	runs := fresh.Segment(layout.runes, dir)
	want := make([]bidi.Level, len(layout.runes))
	for i := 0; i < runs.NumRuns(); i++ {
		run := runs.Run(i)
		for j := run.Start; j < run.End; j++ {
			want[j] = run.Level
		}
	}
	items := layout.itemize(0, len(layout.runes))

	pos := 0
	for _, item := range items {
		if item.start != pos || item.end <= item.start || item.end > len(layout.runes) {
			t.Fatalf(
				"invalid item [%d, %d) at rune %d",
				item.start,
				item.end,
				pos,
			)
		}
		for j := item.start; j < item.end; j++ {
			if item.level != want[j] {
				t.Fatalf(
					"rune %d of item [%d, %d) has level %d, want %d",
					j,
					item.start,
					item.end,
					item.level,
					want[j],
				)
			}
		}
		pos = item.end
	}
	if pos != len(want) {
		t.Fatalf("items cover %d runes, want %d", pos, len(want))
	}
}
