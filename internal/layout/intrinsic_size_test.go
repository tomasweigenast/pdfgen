package layout

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// sizedBox lays out a document whose body is bodyWidth wide, with a font in
// which every character is 10px wide, and returns the first box made by an
// element called tag.
func sizedBox(t *testing.T, bodyWidth int, tag, html string) boxes.Box {
	t.Helper()
	noLogs(t)
	pages := paginate(t, `<style>@page { size: 1000px; margin: 0 }
	  body { margin: 0; width: `+strconv.Itoa(bodyWidth)+`px; font: 10px testfont }
	  td { padding: 0 }</style>`+html)
	for _, page := range pages {
		for b := range boxes.Descendants(page, false) {
			if b.Base().ElementTag == tag {
				return b
			}
		}
	}
	t.Fatalf("no %s box in %q", tag, html)
	return nil
}

func TestIntrinsicSizeKeywordsOnBlocks(t *testing.T) {
	const text = `aa bbbb` // min-content 40px, max-content 70px
	for _, tt := range []struct {
		name  string
		body  int
		style string
		want  float64
	}{
		{"min-content", 100, "width:min-content", 40},
		{"max-content", 100, "width:max-content", 70},
		{"max-content wider than the container", 50, "width:max-content", 70},
		{"fit-content with room", 100, "width:fit-content", 70},
		{"fit-content without room", 50, "width:fit-content", 50},
		{"fit-content narrower than min-content", 30, "width:fit-content", 40},
		{"fit-content with margins", 100, "width:fit-content;margin:0 30px", 40},
		{"fit-content() between the limits", 100, "width:fit-content(60px)", 60},
		{"fit-content() below min-content", 100, "width:fit-content(20px)", 40},
		{"fit-content() above max-content", 100, "width:fit-content(200px)", 70},
		{"fit-content() percentage", 100, "width:fit-content(50%)", 50},
		{"fit-content() em", 100, "width:fit-content(5em)", 50},
		{"fit-content() calc", 100, "width:fit-content(calc(10px + 40%))", 50},
		{"auto", 100, "width:auto", 100},
		{"border-box", 100, "box-sizing:border-box;padding:0 10px;width:max-content", 70},
		{"padding-box", 100, "box-sizing:padding-box;padding:0 10px;border:5px solid;width:max-content", 70},
		{"fit-content() with border-box", 100, "box-sizing:border-box;padding:0 10px;width:fit-content(60px)", 40},
		{"fit-content with padding", 100, "padding:0 10px;width:fit-content", 70},
		{"fit-content with padding and no room", 60, "padding:0 10px;width:fit-content", 40},
		{"min-width max-content", 100, "width:10px;min-width:max-content", 70},
		{"min-width min-content", 100, "width:10px;min-width:min-content", 40},
		{"max-width min-content", 100, "max-width:min-content", 40},
		{"max-width max-content", 100, "max-width:max-content", 70},
		{"max-width fit-content", 50, "max-width:fit-content", 50},
		{"min-width wins over max-width", 100, "min-width:max-content;max-width:min-content", 70},
		{"width limited by max-width", 100, "width:max-content;max-width:50px", 50},
		{"width raised by min-width", 100, "width:min-content;min-width:60px", 60},
		{"percentage in the box", 200, "width:max-content;padding:0 10%", 70},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, tt.body, "div", `<div style="`+tt.style+`">`+text+`</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeKeywordsOnBlockAxisAreAuto(t *testing.T) {
	for _, style := range []string{
		"", "height:min-content", "height:max-content", "height:fit-content",
		"height:fit-content(10px)", "min-height:max-content", "max-height:min-content",
		"max-height:fit-content(1px)", "block-size:max-content",
		"height:fit-content(calc(1em))", "max-height:fit-content(calc(1em))",
	} {
		t.Run(style, func(t *testing.T) {
			box := sizedBox(t, 50, "div", `<div style="`+style+`">aa bb cc dd ee</div>`)
			// Five words of two characters in 50px: three lines of 10px.
			if got := box.Base().Height.V; got != 30 {
				t.Fatalf("height = %g, want 30", got)
			}
		})
	}
}

func TestIntrinsicSizeInlineSize(t *testing.T) {
	box := sizedBox(t, 100, "div", `<div style="inline-size:max-content">aa bbbb</div>`)
	if got := box.Base().Width.V; got != 70 {
		t.Fatalf("width = %g, want 70", got)
	}
}

func TestIntrinsicSizeContents(t *testing.T) {
	for _, tt := range []struct {
		name, html string
		body       int
		want       float64
	}{
		{"empty", `<div style="width:min-content"></div>`, 100, 0},
		{"empty with padding", `<div style="width:max-content;padding:0 7px"></div>`, 100, 0},
		{"long word is the minimum", `<div style="width:min-content">aaaaaaaaaaaa b</div>`, 100, 120},
		{"long word beyond fit-content", `<div style="width:fit-content">aaaaaaaaaaaa</div>`, 100, 120},
		{"long word with fit-content()", `<div style="width:fit-content(30px)">aaaaaaaaaaaa</div>`, 100, 120},
		{"nowrap", `<div style="width:min-content;white-space:nowrap">aa bbbb</div>`, 100, 70},
		{"children", `<div style="width:max-content"><p>aa</p><p>aaaa bb</p></div>`, 100, 70},
		{"child with its own keyword", `<div style="width:max-content"><p style="width:min-content">aa bbbb</p></div>`, 100, 70},
		{"fixed child", `<div style="width:min-content"><p style="width:90px">a</p></div>`, 100, 90},
		{"inline-block child", `<div style="width:max-content">a<span style="display:inline-block;width:25px"></span></div>`, 100, 35},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, tt.body, "div", tt.html)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeKeywordsOnFloatsAndInlineBlocks(t *testing.T) {
	for _, tt := range []struct {
		name, style string
		want        float64
	}{
		{"float min-content", "float:left;width:min-content", 40},
		{"float max-content", "float:left;width:max-content", 70},
		{"float fit-content()", "float:left;width:fit-content(50px)", 50},
		{"inline-block min-content", "display:inline-block;width:min-content", 40},
		{"inline-block max-content", "display:inline-block;width:max-content", 70},
		{"inline-block fit-content", "display:inline-block;width:fit-content", 70},
		{"absolute min-content", "position:absolute;width:min-content", 40},
		{"absolute max-content", "position:absolute;width:max-content", 70},
		{"absolute fit-content", "position:absolute;left:0;width:fit-content", 70},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`">aa bbbb</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeKeywordsOnFlexAndGrid(t *testing.T) {
	for _, tt := range []struct {
		name, html string
		want       float64
	}{
		{"flex item min-content", `<div style="display:flex"><div style="width:min-content;flex:none">aa bbbb</div></div>`, 40},
		{"flex item max-content", `<div style="display:flex"><div style="width:max-content;flex:none">aa bbbb</div></div>`, 70},
		{"flex item fit-content()", `<div style="display:flex"><div style="width:fit-content(50px);flex:none">aa bbbb</div></div>`, 50},
		{"flex container", `<div style="display:flex;width:max-content"><span>aa</span><span>bbbb</span></div>`, 60},
		{"flex container min-content", `<div style="display:flex;width:min-content"><span>aa</span><span>bbbb</span></div>`, 60},
		{"grid container", `<div style="display:grid;width:max-content"><span>aa bbbb</span></div>`, 70},
		{"grid container min-content", `<div style="display:grid;width:min-content"><span>aa bbbb</span></div>`, 40},
		{"flex item min-width", `<div style="display:flex"><div style="min-width:max-content;flex:none;width:0">aa bbbb</div></div>`, 70},
	} {
		t.Run(tt.name, func(t *testing.T) {
			boxList := []boxes.Box{}
			noLogs(t)
			page := onlyPage(t, paginate(t, `<style>@page { size: 1000px; margin: 0 } body { margin: 0; width: 100px; font: 10px testfont }</style>`+tt.html))
			for b := range boxes.Descendants(page, false) {
				if b.Base().ElementTag == "div" {
					boxList = append(boxList, b)
				}
			}
			target := boxList[0]
			if !strings.Contains(tt.name, "container") {
				target = boxList[1]
			}
			if got := target.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeKeywordsOnTablesAreAuto(t *testing.T) {
	for _, style := range []string{"width:min-content", "width:max-content", "width:fit-content", "width:fit-content(5px)"} {
		t.Run(style, func(t *testing.T) {
			auto := sizedBox(t, 100, "td", `<table style="float:left"><tr><td>aa bbbb</td></tr></table>`)
			cell := sizedBox(t, 100, "td", `<table style="float:left"><tr><td style="`+style+`">aa bbbb</td></tr></table>`)
			if got, want := cell.Base().Width.V, auto.Base().Width.V; got != want {
				t.Fatalf("cell width = %g, want %g like auto", got, want)
			}
			table := sizedBox(t, 100, "table", `<table style="float:left;`+style+`"><tr><td>aa bbbb</td></tr></table>`)
			if got := table.Base().Width.V; got != 70 {
				t.Fatalf("table width = %g, want 70 like auto", got)
			}
		})
	}
}

func TestIntrinsicSizeKeywordsOnReplacedElements(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 60, 40))); err != nil {
		t.Fatal(err)
	}
	src := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(data.Bytes()) + `"`
	for _, tt := range []struct {
		name, style   string
		width, height float64
	}{
		{"natural size", "", 60, 40},
		{"min-content", "width:min-content", 60, 40},
		{"max-content", "width:max-content", 60, 40},
		{"fit-content", "width:fit-content", 60, 40},
		{"fit-content()", "width:fit-content(10px)", 60, 40},
		{"height keyword", "height:max-content", 60, 40},
		{"ratio from the height", "width:max-content;height:20px", 30, 20},
		{"ratio from the width", "width:30px;height:max-content", 30, 20},
		{"block", "display:block;width:max-content", 60, 40},
		{"max-width keyword", "max-width:min-content", 60, 40},
		{"min-height keyword", "min-height:min-content", 60, 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "img", src+` style="`+tt.style+`">`)
			if w, h := box.Base().Width.V, box.Base().Height.V; w != tt.width || h != tt.height {
				t.Fatalf("size = %gx%g, want %gx%g", w, h, tt.width, tt.height)
			}
		})
	}
}

func TestIntrinsicSizeReplacedInsideShrinkToFit(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 60, 40))); err != nil {
		t.Fatal(err)
	}
	src := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(data.Bytes()) + `" style="width:max-content;display:block">`
	box := sizedBox(t, 100, "div", `<div style="width:max-content">`+src+`</div>`)
	if got := box.Base().Width.V; got != 60 {
		t.Fatalf("width = %g, want 60", got)
	}
}

func TestIntrinsicSizeKeywordsAreHostileSafe(t *testing.T) {
	const depth = 200
	nested := strings.Repeat(`<div style="width:max-content;min-width:min-content;max-width:fit-content">`, depth) +
		`aa bbbb` + strings.Repeat(`</div>`, depth)
	pages, err := paginateWithin(t, 30*time.Second, `<style>body { font: 10px testfont }</style>`+nested)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("no pages")
	}
	many := strings.Repeat(`<p style="width:fit-content(calc(1px + 1%))">aa bbbb cc</p>`, 500)
	if _, err := paginateWithin(t, 30*time.Second, `<style>body { font: 10px testfont }</style>`+many); err != nil {
		t.Fatal(err)
	}
}

func TestIntrinsicSizeLimitsOnFixedWidth(t *testing.T) {
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"max-width min-content", "width:80px;max-width:min-content", 40},
		{"max-width max-content", "width:80px;max-width:max-content", 70},
		{"max-width fit-content(50px)", "width:80px;max-width:fit-content(50px)", 50},
		{"min-width min-content", "width:10px;min-width:min-content", 40},
		{"min-width max-content", "width:10px;min-width:max-content", 70},
		{"min-width fit-content(50%)", "width:10px;min-width:fit-content(50%)", 50},
		{"min-width fit-content() above max-content", "width:10px;min-width:fit-content(200px)", 70},
		{"min-width fit-content() below min-content", "width:10px;min-width:fit-content(20px)", 40},
		{"max-width fit-content() below min-content", "width:80px;max-width:fit-content(10px)", 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`">aa bbbb</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeFitContentFunctionWithBoxSizing(t *testing.T) {
	for _, tt := range []struct {
		name  string
		body  int
		style string
		want  float64
	}{
		{"content-box", 100, "padding:0 10px;width:fit-content(50%)", 50},
		{"border-box", 100, "box-sizing:border-box;padding:0 10px;width:fit-content(50%)", 40},
		{"border-box with room", 100, "box-sizing:border-box;padding:0 4px;width:fit-content(50%)", 42},
		{"border-box percentage padding", 100, "box-sizing:border-box;padding:0 2%;width:fit-content(50%)", 46},
		{"border-box percentage padding and argument", 100, "box-sizing:border-box;padding:0 2%;width:fit-content(60%)", 56},
		{"padding-box", 100, "box-sizing:padding-box;padding:0 4px;border:5px solid;width:fit-content(50%)", 42},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, tt.body, "div", `<div style="`+tt.style+`">aa bbbb</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeFitContentInInsetModifiedContainingBlock(t *testing.T) {
	// The available space of an absolutely positioned box is its
	// inset-modified containing block (CSS Position 3 §4), so the fit-content
	// keyword has to subtract the insets that are not auto.
	const text = `aa bb cc dd ee` // min-content 20px, max-content 140px
	absoluteWidth := func(t *testing.T, style string) float64 {
		t.Helper()
		noLogs(t)
		page := onlyPage(t, paginate(t, `<style>@page { size: 1000px; margin: 0 }
		  body { margin: 0; width: 100px; font: 10px testfont }</style>
		  <div style="position:relative;width:100px"><div style="position:absolute;`+style+`">`+text+`</div></div>`))
		for b := range boxes.Descendants(page, false) {
			if b.Base().Style.Position().Keyword == "absolute" {
				return b.Base().Width.V
			}
		}
		t.Fatal("no absolutely positioned box")
		return 0
	}
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"left and right", "left:0;right:30px;width:fit-content", 70},
		{"right only", "right:30px;width:fit-content", 70},
		{"left only", "left:30px;width:fit-content", 70},
		// The automatic width already shrinks to the space that the insets
		// leave, so the keyword has to agree with it.
		{"auto for comparison", "left:0;right:30px;width:auto", 70},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := absoluteWidth(t, tt.style); got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeOnTightInlineLevelBoxes(t *testing.T) {
	for _, tt := range []struct {
		name  string
		body  int
		style string
		want  float64
	}{
		{"float", 50, "float:left;width:fit-content", 50},
		{"float below min-content", 30, "float:left;width:min-content", 40},
		{"float with a margin", 100, "float:left;width:fit-content;margin-right:30px", 70},
		{"float fit-content()", 100, "float:left;width:fit-content(50%)", 50},
		{"inline-block", 50, "display:inline-block;width:fit-content;vertical-align:top", 50},
		{"inline-block with a margin", 100, "display:inline-block;width:fit-content;margin-right:30px;vertical-align:top", 70},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, tt.body, "div", `<div style="`+tt.style+`">aa bbbb</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeKeywordsOnGridItems(t *testing.T) {
	for _, tt := range []struct {
		name, style string
		want        float64
	}{
		{"min-content", "justify-self:start;width:min-content", 40},
		{"max-content", "justify-self:start;width:max-content", 70},
		{"fit-content(50px)", "justify-self:start;width:fit-content(50px)", 50},
		{"min-width max-content", "justify-self:start;width:10px;min-width:max-content", 70},
	} {
		t.Run(tt.name, func(t *testing.T) {
			noLogs(t)
			page := onlyPage(t, paginate(t, `<style>@page { size: 1000px; margin: 0 }
			  body { margin: 0; width: 100px; font: 10px testfont }</style>
			  <div style="display:grid;grid-template-columns:100px"><div style="`+tt.style+`">aa bbbb</div></div>`))
			var divs []boxes.Box
			for b := range boxes.Descendants(page, false) {
				if b.Base().ElementTag == "div" {
					divs = append(divs, b)
				}
			}
			if len(divs) < 2 {
				t.Fatalf("found %d divs, want at least 2", len(divs))
			}
			if got := divs[1].Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeEmptyContents(t *testing.T) {
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"fit-content()", "width:fit-content(10px)", 0},
		{"fit-content() with padding", "width:fit-content(10px);padding:0 7px", 0},
		{"min-content", "width:min-content", 0},
		{"max-content with padding", "width:max-content;padding:0 7px", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`"></div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeExtremeArguments(t *testing.T) {
	for _, style := range []string{
		"width:fit-content(1e30px)",
		"width:fit-content(1e30%)",
		"width:fit-content(calc(1e30px + 1%))",
		"max-width:fit-content(1e30%)",
		"min-width:fit-content(0)",
		"min-width:fit-content(1000000%)",
	} {
		t.Run(style, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+style+`">aa bbbb</div>`)
			w := box.Base().Width.V
			if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
				t.Fatalf("content width = %g, want a finite non-negative number", w)
			}
		})
	}
}

func TestIntrinsicSizeFitContentMathArgument(t *testing.T) {
	// A math function in the argument is computed like any length, but the
	// keyword stays: the size is still the fit-content size clamped between
	// the intrinsic sizes.
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"below min-content", "width:fit-content(calc(1em))", 40},
		{"above max-content", "width:fit-content(calc(10em))", 70},
		{"between the limits", "width:fit-content(calc(10px + 2em))", 40},
		{"min-width", "width:10px;min-width:fit-content(calc(1em))", 40},
		{"max-width", "max-width:fit-content(calc(1em))", 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`">aa bbbb</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeAtomicInlineContent(t *testing.T) {
	const atomic = `<span style="display:inline-block;width:3px;height:2px;vertical-align:top"></span>` +
		`<span style="display:inline-block;width:2px;height:2px;vertical-align:top"></span>`
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"min-content", "width:min-content", 3},
		{"max-content", "width:max-content", 5},
		{"fit-content", "width:fit-content", 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`">`+atomic+`</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}

	// Words and atomic inlines are both unbreakable: the minimum is the wider
	// of them and the maximum adds their widths.
	const mixed = `a<span style="display:inline-block;width:25px;height:2px;vertical-align:top"></span>bbbb`
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"min-content", "width:min-content", 40},
		{"max-content", "width:max-content", 75},
	} {
		t.Run("mixed words and inlines/"+tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`">`+mixed+`</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeOnFlexColumnContainer(t *testing.T) {
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"max-content", "width:max-content", 80},
		{"min-content", "width:min-content", 80},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="display:flex;flex-direction:column;`+
				tt.style+`"><span>aaaaaaaa</span><span>bb</span></div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeOnLogicalProperties(t *testing.T) {
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"inline-size min-content", "inline-size:min-content", 40},
		{"inline-size fit-content", "inline-size:fit-content", 70},
		{"min-inline-size max-content", "width:10px;min-inline-size:max-content", 70},
		{"min-inline-size fit-content(50%)", "width:10px;min-inline-size:fit-content(50%)", 50},
		{"max-inline-size min-content", "max-inline-size:min-content", 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`">aa bbbb</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeNestedContentWidths(t *testing.T) {
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"max-content", "width:max-content", 70},
		{"min-content", "width:min-content", 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`">`+
				`<div style="width:max-content">aa bbbb</div></div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeFitContentLimitsWithPercentageFunction(t *testing.T) {
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"max-width", "box-sizing:border-box;padding:0 10px;max-width:fit-content(50%)", 40},
		{"min-width", "box-sizing:border-box;padding:0 10px;width:10px;min-width:fit-content(50%)", 40},
		{"min-width above the maximum", "box-sizing:border-box;padding:0 10px;width:10px;min-width:fit-content(90%)", 70},
	} {
		t.Run(tt.name, func(t *testing.T) {
			box := sizedBox(t, 100, "div", `<div style="`+tt.style+`">aa bbbb</div>`)
			if got := box.Base().Width.V; got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}

func TestIntrinsicSizeAbsoluteFitContentArgument(t *testing.T) {
	// The argument of fit-content() is a percentage of the containing block,
	// not of its inset-modified size (CSS Sizing 3 §5.2, CSS Position 3 §4).
	absoluteWidth := func(t *testing.T, style string) float64 {
		t.Helper()
		noLogs(t)
		page := onlyPage(t, paginate(t, `<style>@page { size: 1000px; margin: 0 }
		  body { margin: 0; width: 100px; font: 10px testfont }</style>
		  <div style="position:relative;width:100px"><div style="position:absolute;`+style+`">aa bbbb</div></div>`))
		for b := range boxes.Descendants(page, false) {
			if b.Base().Style.Position().Keyword == "absolute" {
				return b.Base().Width.V
			}
		}
		t.Fatal("no absolutely positioned box")
		return 0
	}
	for _, tt := range []struct {
		name  string
		style string
		want  float64
	}{
		{"keyword uses the inset-modified size", "left:0;right:30px;width:fit-content", 70},
		{"function uses the containing block", "left:0;right:30px;width:fit-content(50%)", 50},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := absoluteWidth(t, tt.style); got != tt.want {
				t.Fatalf("content width = %g, want %g", got, tt.want)
			}
		})
	}
}
