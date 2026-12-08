package layout

import (
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// gridPage lays out source on one page and returns the html box and the
// only child of its body, which is the grid container under test.
func gridPage(t *testing.T, source string) (html, article boxes.Box) {
	t.Helper()
	page := onlyPage(t, paginate(t, source))
	html, body := pageBody(t, page)
	return html, expectChildren(t, body, 1)[0]
}

func posX(box boxes.Box) float64      { return box.Base().PositionX }
func posY(box boxes.Box) float64      { return box.Base().PositionY }
func boxWidth(box boxes.Box) float64  { return box.Base().Width.V }
func boxHeight(box boxes.Box) float64 { return box.Base().Height.V }

func TestGridEmpty(t *testing.T) {
	noLogs(t)
	html, article := gridPage(t, `
      <article style="display: grid">
      </article>
    `)
	wantFloat(t, "article x", posX(article), 0)
	wantFloat(t, "article y", posY(article), 0)
	wantFloat(t, "article width", boxWidth(article), boxWidth(html))
	wantFloat(t, "article height", boxHeight(article), 0)
}

func TestGridSingleItem(t *testing.T) {
	noLogs(t)
	html, article := gridPage(t, `
      <article style="display: grid">
        <div>a</div>
      </article>
    `)
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "article x", posX(article), 0)
	wantFloat(t, "div x", posX(div), 0)
	wantFloat(t, "article y", posY(article), 0)
	wantFloat(t, "div y", posY(div), 0)
	wantFloat(t, "article width", boxWidth(article), boxWidth(html))
	wantFloat(t, "div width", boxWidth(div), boxWidth(html))
}

func TestGridSingleAutoWidth(t *testing.T) {
	noLogs(t)
	html, article := gridPage(t, `
      <article style="display: grid">
        <div style="padding: 0 2px; justify-self: start"></div>
      </article>
    `)
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "article x", posX(article), 0)
	wantFloat(t, "div x", posX(div), 0)
	wantFloat(t, "article y", posY(article), 0)
	wantFloat(t, "div y", posY(div), 0)
	wantFloat(t, "article width", boxWidth(article), boxWidth(html))
	wantFloat(t, "div width", boxWidth(div), 0)
	wantFloat(t, "div padding width", div.Base().PaddingWidth(), 4)
}

func TestGridSinglePercentageWidth(t *testing.T) {
	noLogs(t)
	html, article := gridPage(t, `
      <article style="display: grid">
        <div style="justify-self: start; width: 100%"></div>
      </article>
    `)
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "article x", posX(article), 0)
	wantFloat(t, "div x", posX(div), 0)
	wantFloat(t, "article y", posY(article), 0)
	wantFloat(t, "div y", posY(div), 0)
	wantFloat(t, "article width", boxWidth(article), boxWidth(html))
	wantFloat(t, "div padding width", div.Base().PaddingWidth(), boxWidth(html))
}

func TestGridRows(t *testing.T) {
	noLogs(t)
	html, article := gridPage(t, `
      <article style="display: grid">
        <div>a</div>
        <div>b</div>
        <div>c</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	divA, divB, divC := kids[0], kids[1], kids[2]
	requireEqual(t, "x", posX(divA), posX(divB), posX(divC), 0)
	if !(posY(divA) < posY(divB) && posY(divB) < posY(divC)) {
		t.Fatalf("rows are not stacked: y = %v, %v, %v", posY(divA), posY(divB), posY(divC))
	}
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC))
	requireEqual(t, "width", boxWidth(divA), boxWidth(divB), boxWidth(divC), boxWidth(html), boxWidth(article))
}

func TestGridTemplateFr(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-rows: auto 1fr;
          grid-template-columns: auto 1fr;
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div>a</div> <div>b</div>
        <div>c</div> <div>d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	wantFloat(t, "div a x", posX(divA), 0)
	wantFloat(t, "div c x", posX(divC), 0)
	wantFloat(t, "div b x", posX(divB), 2)
	wantFloat(t, "div d x", posX(divD), 2)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), boxHeight(divD), 2)
	wantFloat(t, "div a width", boxWidth(divA), 2)
	wantFloat(t, "div c width", boxWidth(divC), 2)
	wantFloat(t, "div b width", boxWidth(divB), 8)
	wantFloat(t, "div d width", boxWidth(divD), 8)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateAreas(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-areas: 'a b' 'c d';
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div>a</div> <div>b</div>
        <div>c</div> <div>d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	wantFloat(t, "div a x", posX(divA), 0)
	wantFloat(t, "div c x", posX(divC), 0)
	wantFloat(t, "div b x", posX(divB), 5)
	wantFloat(t, "div d x", posX(divD), 5)
	wantFloat(t, "div a y", posY(divA), 0)
	wantFloat(t, "div b y", posY(divB), 0)
	wantFloat(t, "div c y", posY(divC), 2)
	wantFloat(t, "div d y", posY(divD), 2)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), boxHeight(divD), 2)
	requireEqual(t, "width", boxWidth(divA), boxWidth(divB), boxWidth(divC), boxWidth(divD), 5)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateAreasGridArea(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-areas: 'b a' 'd c';
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div style="grid-area: a">a</div> <div style="grid-area: b">b</div>
        <div style="grid-area: c">c</div> <div style="grid-area: d">d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	wantFloat(t, "div b x", posX(divB), 0)
	wantFloat(t, "div d x", posX(divD), 0)
	wantFloat(t, "div a x", posX(divA), 5)
	wantFloat(t, "div c x", posX(divC), 5)
	wantFloat(t, "div a y", posY(divA), 0)
	wantFloat(t, "div b y", posY(divB), 0)
	wantFloat(t, "div c y", posY(divC), 2)
	wantFloat(t, "div d y", posY(divD), 2)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), boxHeight(divD), 2)
	requireEqual(t, "width", boxWidth(divA), boxWidth(divB), boxWidth(divC), boxWidth(divD), 5)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateAreasEmptyRow(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-areas: 'b a' 'd a' 'd c';
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div style="grid-area: a">a</div> <div style="grid-area: b">b</div>
        <div style="grid-area: c">c</div> <div style="grid-area: d">d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	wantFloat(t, "div b x", posX(divB), 0)
	wantFloat(t, "div d x", posX(divD), 0)
	wantFloat(t, "div a x", posX(divA), 5)
	wantFloat(t, "div c x", posX(divC), 5)
	wantFloat(t, "div a y", posY(divA), 0)
	wantFloat(t, "div b y", posY(divB), 0)
	wantFloat(t, "div c y", posY(divC), 2)
	wantFloat(t, "div d y", posY(divD), 2)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), boxHeight(divD), 2)
	requireEqual(t, "width", boxWidth(divA), boxWidth(divB), boxWidth(divC), boxWidth(divD), 5)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateAreasMultipleRows(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-areas: 'b a' 'd a' '. c';
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div style="grid-area: a">a</div> <div style="grid-area: b">b</div>
        <div style="grid-area: c">c</div> <div style="grid-area: d">d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	wantFloat(t, "div b x", posX(divB), 0)
	wantFloat(t, "div d x", posX(divD), 0)
	wantFloat(t, "div a x", posX(divA), 5)
	wantFloat(t, "div c x", posX(divC), 5)
	wantFloat(t, "div a y", posY(divA), 0)
	wantFloat(t, "div b y", posY(divB), 0)
	wantFloat(t, "div c y", posY(divC), 4)
	wantFloat(t, "div d y", posY(divD), 2)
	wantFloat(t, "div a height", boxHeight(divA), 4)
	requireEqual(t, "height", boxHeight(divB), boxHeight(divC), boxHeight(divD), 2)
	requireEqual(t, "width", boxWidth(divA), boxWidth(divB), boxWidth(divC), boxWidth(divD), 5)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateAreasMultipleColumns(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-areas: 'b b' 'c a';
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div style="grid-area: a">a</div>
        <div style="grid-area: b">b</div>
        <div style="grid-area: c">c</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	divA, divB, divC := kids[0], kids[1], kids[2]
	wantFloat(t, "div b x", posX(divB), 0)
	wantFloat(t, "div c x", posX(divC), 0)
	wantFloat(t, "div a x", posX(divA), 5)
	wantFloat(t, "div a y", posY(divA), 2)
	wantFloat(t, "div c y", posY(divC), 2)
	wantFloat(t, "div b y", posY(divB), 0)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), 2)
	requireEqual(t, "width", boxWidth(divA), boxWidth(divC), 5)
	wantFloat(t, "div b width", boxWidth(divB), 10)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateAreasOverlap(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-areas: 'a b' 'c d';
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div style="grid-area: a">a</div>
        <div style="grid-area: a">a</div>
        <div style="grid-area: a">a</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	divA1, divA2, divA3 := kids[0], kids[1], kids[2]
	requireEqual(t, "x", posX(divA1), posX(divA2), posX(divA3), 0)
	requireEqual(t, "y", posY(divA1), posY(divA2), posY(divA3), 0)
	// 2 + (10-2) / 2
	requireEqual(t, "width", boxWidth(divA1), boxWidth(divA2), boxWidth(divA3), 6)
	requireEqual(t, "height", boxHeight(divA1), boxHeight(divA2), boxHeight(divA3), 2)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateBigSpan(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-columns: 50% 50%;
          line-height: 1;
          width: 6px;
        }
      </style>
      <article>
        <div>a</div>
        <div style="grid-row: span 2">b b b b</div>
        <div>a</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	wantFloat(t, "div 1 x", posX(div1), 0)
	wantFloat(t, "div 3 x", posX(div3), 0)
	wantFloat(t, "div 2 x", posX(div2), 3)
	wantFloat(t, "div 1 y", posY(div1), 0)
	wantFloat(t, "div 2 y", posY(div2), 0)
	wantFloat(t, "div 3 y", posY(div3), 4)
	requireEqual(t, "width", boxWidth(div1), boxWidth(div2), boxWidth(div3), 3)
	requireEqual(t, "height", boxHeight(div1), boxHeight(div3), 4)
	requireEqual(t, "span height", boxHeight(div2), boxHeight(article), 8)
	wantFloat(t, "article width", boxWidth(article), 6)
}

func TestGridTemplateMultipleBigSpan(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-columns: 50% 50%;
          line-height: 1;
          width: 6px;
        }
      </style>
      <article>
        <div>a</div>
        <div style="grid-row: span 3">b b b b b b</div>
        <div>a</div>
        <div>a</div>
        <div style="grid-row: span 2">c</div>
      </article>
    `)
	kids := expectChildren(t, article, 5)
	div1, div2, div3, div4, div5 := kids[0], kids[1], kids[2], kids[3], kids[4]
	requireEqual(t, "x", posX(div1), posX(div3), posX(div4), 0)
	wantFloat(t, "div 5 x", posX(div5), 0)
	wantFloat(t, "div 2 x", posX(div2), 3)
	wantFloat(t, "div 1 y", posY(div1), 0)
	wantFloat(t, "div 2 y", posY(div2), 0)
	wantFloat(t, "div 3 y", posY(div3), 4)
	wantFloat(t, "div 4 y", posY(div4), 8)
	wantFloat(t, "div 5 y", posY(div5), 12)
	requireEqual(t, "width", boxWidth(div1), boxWidth(div2), boxWidth(div3), boxWidth(div5), 3)
	wantFloat(t, "div 4 width", boxWidth(div4), 3)
	requireEqual(t, "height", boxHeight(div1), boxHeight(div3), boxHeight(div4), 4)
	wantFloat(t, "div 2 height", boxHeight(div2), 12)
	wantFloat(t, "div 5 height", boxHeight(div5), 2)
	wantFloat(t, "article height", boxHeight(article), 14)
	wantFloat(t, "article width", boxWidth(article), 6)
}

func TestGridTemplateAreasSpanOverflow(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-columns: 50% 50%;
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div style="">a</div>
        <div style="grid-column: span 2">a</div>
        <div style="">a</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	divA1, divA2, divA3 := kids[0], kids[1], kids[2]
	requireEqual(t, "x", posX(divA1), posX(divA2), posX(divA3), 0)
	wantFloat(t, "div a1 y", posY(divA1), 0)
	wantFloat(t, "div a2 y", posY(divA2), 2)
	wantFloat(t, "div a3 y", posY(divA3), 4)
	requireEqual(t, "narrow width", boxWidth(divA1), boxWidth(divA3), 5)
	wantFloat(t, "div a2 width", boxWidth(divA2), 10)
	requireEqual(t, "height", boxHeight(divA1), boxHeight(divA2), boxHeight(divA3), 2)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateAreasExtraSpan(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-areas: 'a . b' 'c d d';
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div style="grid-area: a">a</div>
        <div style="grid-area: b">b</div>
        <div style="grid-area: c">c</div>
        <div style="grid-area: d">d</div>
        <div style="grid-row: span 2; grid-column: span 2">e</div>
        <div>f</div>
      </article>
    `)
	kids := expectChildren(t, article, 6)
	divA, divB, divC, divD, divE, divF := kids[0], kids[1], kids[2], kids[3], kids[4], kids[5]
	requireEqual(t, "x", posX(divA), posX(divC), posX(divE), 0)
	// 2 + (10 - 2×3) / 2
	wantFloat(t, "div d x", posX(divD), 4)
	requireEqual(t, "x", posX(divB), posX(divF), 6)
	requireEqual(t, "y", posY(divA), posY(divB), 0)
	requireEqual(t, "y", posY(divC), posY(divD), 2)
	requireEqual(t, "y", posY(divE), posY(divF), 4)
	requireEqual(t, "narrow width", boxWidth(divA), boxWidth(divB), boxWidth(divC), boxWidth(divF), 4)
	requireEqual(t, "wide width", boxWidth(divD), boxWidth(divE), 6)
	for _, div := range boxes.ChildrenOf(article) {
		wantFloat(t, "height", boxHeight(div), 2)
	}
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateAreasExtraSpanDense(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-auto-flow: dense;
          grid-template-areas: 'a . b' 'c d d';
          line-height: 1;
          width: 9px;
        }
      </style>
      <article>
        <div style="grid-area: a">a</div>
        <div style="grid-area: b">b</div>
        <div style="grid-area: c">c</div>
        <div style="grid-area: d">d</div>
        <div style="grid-row: span 2; grid-column: span 2">e</div>
        <div>f</div>
      </article>
    `)
	kids := expectChildren(t, article, 6)
	divA, divB, divC, divD, divE, divF := kids[0], kids[1], kids[2], kids[3], kids[4], kids[5]
	requireEqual(t, "x", posX(divA), posX(divC), posX(divE), 0)
	requireEqual(t, "x", posX(divD), posX(divF), 3)
	wantFloat(t, "div b x", posX(divB), 6)
	requireEqual(t, "y", posY(divA), posY(divB), posY(divF), 0)
	requireEqual(t, "y", posY(divC), posY(divD), 2)
	wantFloat(t, "div e y", posY(divE), 4)
	requireEqual(t, "narrow width", boxWidth(divA), boxWidth(divB), boxWidth(divC), boxWidth(divF), 3)
	requireEqual(t, "wide width", boxWidth(divD), boxWidth(divE), 6)
	for _, div := range boxes.ChildrenOf(article) {
		wantFloat(t, "height", boxHeight(div), 2)
	}
	wantFloat(t, "article height", boxHeight(article), 6)
	wantFloat(t, "article width", boxWidth(article), 9)
}

func TestGridAreaMultipleValues(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-columns: 5px 5px;
          grid-template-rows: 2px 2px;
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div style="grid-area: 2 / 1 / 3 / 2">a</div>
        <div style="grid-area: 1 / 1 / 2 / 3">b</div>
        <div style="grid-area: 2 / 2 / 3 / 3">c</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	divA, divB, divC := kids[0], kids[1], kids[2]
	requireEqual(t, "x", posX(divA), posX(divB), 0)
	wantFloat(t, "div c x", posX(divC), 5)
	wantFloat(t, "div b y", posY(divB), 0)
	requireEqual(t, "y", posY(divA), posY(divC), 2)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), 2)
	requireEqual(t, "narrow width", boxWidth(divA), boxWidth(divC), 5)
	wantFloat(t, "div b width", boxWidth(divB), 10)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateRepeatFr(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-columns: repeat(2, 1fr 2fr);
          line-height: 1;
          width: 12px;
        }
      </style>
      <article>
        <div>a</div>
        <div>b</div>
        <div>c</div>
        <div>d</div>
        <div>e</div>
        <div>f</div>
        <div>g</div>
        <div>h</div>
      </article>
    `)
	kids := expectChildren(t, article, 8)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	divE, divF, divG, divH := kids[4], kids[5], kids[6], kids[7]
	requireEqual(t, "x", posX(divA), posX(divE), 0)
	requireEqual(t, "x", posX(divB), posX(divF), 2)
	requireEqual(t, "x", posX(divC), posX(divG), 6)
	requireEqual(t, "x", posX(divD), posX(divH), 8)
	requireEqual(t, "y", posY(divA), posY(divB), 0)
	requireEqual(t, "y", posY(divC), posY(divD), 0)
	requireEqual(t, "y", posY(divE), posY(divF), 2)
	requireEqual(t, "y", posY(divG), posY(divH), 2)
	requireEqual(t, "narrow width", boxWidth(divA), boxWidth(divC), boxWidth(divE), boxWidth(divG), 2)
	requireEqual(t, "wide width", boxWidth(divB), boxWidth(divD), boxWidth(divF), boxWidth(divH), 4)
	for _, div := range kids {
		wantFloat(t, "height", boxHeight(div), 2)
	}
	wantFloat(t, "article width", boxWidth(article), 12)
}

func TestGridTemplateShorthandFr(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template: auto 1fr / auto 1fr auto;
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div>a</div>
        <div>b</div>
        <div>c</div>
        <div>d</div>
        <div>e</div>
        <div>f</div>
      </article>
    `)
	kids := expectChildren(t, article, 6)
	divA, divB, divC, divD, divE, divF := kids[0], kids[1], kids[2], kids[3], kids[4], kids[5]
	requireEqual(t, "x", posX(divA), posX(divD), 0)
	requireEqual(t, "x", posX(divB), posX(divE), 2)
	requireEqual(t, "x", posX(divC), posX(divF), 8)
	requireEqual(t, "y", posY(divA), posY(divB), posY(divC), 0)
	requireEqual(t, "y", posY(divD), posY(divE), posY(divF), 2)
	requireEqual(t, "narrow width", boxWidth(divA), boxWidth(divC), boxWidth(divD), boxWidth(divF), 2)
	requireEqual(t, "wide width", boxWidth(divB), boxWidth(divE), 6)
	for _, div := range kids {
		wantFloat(t, "height", boxHeight(div), 2)
	}
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridShorthandAutoFlowRowsFrSize(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid: auto-flow 1fr / 6px;
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div>a</div>
        <div>b</div>
        <div>c</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	divA, divB, divC := kids[0], kids[1], kids[2]
	requireEqual(t, "x", posX(divA), posX(divB), posX(divC), 0)
	wantFloat(t, "div a y", posY(divA), 0)
	wantFloat(t, "div b y", posY(divB), 2)
	wantFloat(t, "div c y", posY(divC), 4)
	requireEqual(t, "width", boxWidth(divA), boxWidth(divB), boxWidth(divC), 6)
	for _, div := range kids {
		wantFloat(t, "height", boxHeight(div), 2)
	}
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridTemplateFrTooLarge(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-columns: 1fr 1fr;
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div>a</div><div>bbb</div>
      </article>
    `)
	kids := expectChildren(t, article, 2)
	divA, divB := kids[0], kids[1]
	wantFloat(t, "div a x", posX(divA), 0)
	wantFloat(t, "div b x", posX(divB), 4)
	requireEqual(t, "y", posY(divA), posY(divB), 0)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), 2)
	wantFloat(t, "div a width", boxWidth(divA), 4)
	wantFloat(t, "div b width", boxWidth(divB), 6)
	wantFloat(t, "article width", boxWidth(article), 10)
}

func TestGridShorthandAutoFlowColumnsNoneDense(t *testing.T) {
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid: none / auto-flow dense 1fr;
          line-height: 1;
          width: 12px;
        }
      </style>
      <article>
        <div>a</div>
        <div>b</div>
        <div>c</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	divA, divB, divC := kids[0], kids[1], kids[2]
	wantFloat(t, "div a x", posX(divA), 0)
	wantFloat(t, "div b x", posX(divB), 4)
	wantFloat(t, "div c x", posX(divC), 8)
	requireEqual(t, "y", posY(divA), posY(divB), posY(divC), 0)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), 2)
	for _, div := range kids {
		wantFloat(t, "width", boxWidth(div), 4)
	}
	wantFloat(t, "article width", boxWidth(article), 12)
}

func TestGridTemplateFrUndefinedFreeSpace(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-rows: 1fr 1fr;
          grid-template-columns: 1fr 1fr;
          line-height: 1;
          width: 10px;
        }
      </style>
      <article>
        <div>a</div> <div>b<br>b<br>b<br>b</div>
        <div>c</div> <div>d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	requireEqual(t, "x", posX(divA), posX(divC), 0)
	requireEqual(t, "x", posX(divB), posX(divD), 5)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), boxHeight(divD), 8)
	requireEqual(t, "narrow width", boxWidth(divA), boxWidth(divC), 5)
	requireEqual(t, "wide width", boxWidth(divB), boxWidth(divD), 5)
	wantFloat(t, "article width", boxWidth(article), 10)
	wantFloat(t, "article height", boxHeight(article), 16)
}

func TestGridColumnStart(t *testing.T) {
	noLogs(t)
	_, dl := gridPage(t, `
      <style>
        dl {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-columns: max-content auto;
          line-height: 1;
          width: 10px;
        }
        dt {
          display: block;
          grid-column-start: 1;
        }
        dd {
          display: block;
          grid-column-start: 2;
        }
      </style>
      <dl>
        <dt>A</dt>
        <dd>A1</dd>
        <dd>A2</dd>
        <dt>B</dt>
        <dd>B1</dd>
        <dd>B2</dd>
      </dl>
    `)
	kids := expectChildren(t, dl, 6)
	dtA, ddA1, ddA2, dtB, ddB1, ddB2 := kids[0], kids[1], kids[2], kids[3], kids[4], kids[5]
	requireEqual(t, "a y", posY(dtA), posY(ddA1), 0)
	wantFloat(t, "dd a2 y", posY(ddA2), 2)
	requireEqual(t, "b y", posY(dtB), posY(ddB1), 4)
	wantFloat(t, "dd b2 y", posY(ddB2), 6)
	requireEqual(t, "dt x", posX(dtA), posX(dtB), 0)
	requireEqual(t, "dd a x", posX(ddA1), posX(ddA2), 2)
	requireEqual(t, "dd b x", posX(ddB1), posX(ddB2), 2)
}

func TestGridColumnStartBlockified(t *testing.T) {
	noLogs(t)
	_, dl := gridPage(t, `
      <style>
        dl {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-columns: max-content auto;
          line-height: 1;
          width: 10px;
        }
        dt {
          display: inline;
          grid-column-start: 1;
        }
        dd {
          display: inline;
          grid-column-start: 2;
        }
      </style>
      <dl>
        <dt>A</dt>
        <dd>A1</dd>
        <dd>A2</dd>
        <dt>B</dt>
        <dd>B1</dd>
        <dd>B2</dd>
      </dl>
    `)
	kids := expectChildren(t, dl, 6)
	dtA, ddA1, ddA2, dtB, ddB1, ddB2 := kids[0], kids[1], kids[2], kids[3], kids[4], kids[5]
	requireEqual(t, "a y", posY(dtA), posY(ddA1), 0)
	wantFloat(t, "dd a2 y", posY(ddA2), 2)
	requireEqual(t, "b y", posY(dtB), posY(ddB1), 4)
	wantFloat(t, "dd b2 y", posY(ddB2), 6)
	requireEqual(t, "dt x", posX(dtA), posX(dtB), 0)
	requireEqual(t, "dd a x", posX(ddA1), posX(ddA2), 2)
	requireEqual(t, "dd b x", posX(ddB1), posX(ddB2), 2)
}

func TestGridUndefinedFreeSpaceNestedRows(t *testing.T) {
	noLogs(t)
	_, divC := gridPage(t, `
      <style>
        body {
          font-family: testfont;
          font-size: 2px;
          line-height: 1;
        }
        .columns {
          display: grid;
          grid-template-columns: 1fr 1fr;
          width: 8px;
        }
        .rows {
          display: grid;
          grid-template-rows: 1fr 1fr;
        }
      </style>
      <div class="columns">
        <div class="rows">
          <div>aa</div>
          <div>b</div>
        </div>
        <div class="rows">
          <div>c<br>c</div>
          <div>d</div>
        </div>
      </div>
    `)
	kids := expectChildren(t, divC, 2)
	divC1, divC2 := kids[0], kids[1]
	rows1 := expectChildren(t, divC1, 2)
	divR11, divR12 := rows1[0], rows1[1]
	rows2 := expectChildren(t, divC2, 2)
	divR21, divR22 := rows2[0], rows2[1]
	requireEqual(t, "r11 r12 x", posX(divR11), posX(divR12), 0)
	requireEqual(t, "r21 r22 x", posX(divR21), posX(divR22), 4)
	requireEqual(t, "r11 r21 y", posY(divR11), posY(divR21), 0)
	requireEqual(t, "r12 r22 y", posY(divR12), posY(divR22), 4)
	requireEqual(t, "height", boxHeight(divR11), boxHeight(divR12), boxHeight(divR21), boxHeight(divR22), 4)
	requireEqual(t, "width", boxWidth(divR11), boxWidth(divR12), boxWidth(divR21), boxWidth(divR22), 4)
	wantFloat(t, "div c width", boxWidth(divC), 8)
}

func TestGridPadding(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-rows: auto 1fr;
          grid-template-columns: auto 1fr;
          line-height: 1;
          width: 14px;
        }
      </style>
      <article>
        <div style="padding: 1px">a</div> <div>b</div>
        <div>c</div> <div style="padding: 2px">d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	requireEqual(t, "x", posX(divA), posX(divC), divC.Base().ContentBoxX(), 0)
	wantFloat(t, "div a content x", divA.Base().ContentBoxX(), 1)
	requireEqual(t, "x", posX(divB), divB.Base().ContentBoxX(), posX(divD), 4)
	wantFloat(t, "div d content x", divD.Base().ContentBoxX(), 6)
	wantFloat(t, "div a width", boxWidth(divA), 2)
	wantFloat(t, "div b width", boxWidth(divB), 10)
	wantFloat(t, "div c width", boxWidth(divC), 4)
	wantFloat(t, "div d width", boxWidth(divD), 6)
	wantFloat(t, "article width", boxWidth(article), 14)
	requireEqual(t, "y", posY(divA), posY(divB), divB.Base().ContentBoxY(), 0)
	wantFloat(t, "div a content y", divA.Base().ContentBoxY(), 1)
	requireEqual(t, "y", posY(divC), divC.Base().ContentBoxY(), posY(divD), 4)
	wantFloat(t, "div d content y", divD.Base().ContentBoxY(), 6)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divD), 2)
	wantFloat(t, "div b height", boxHeight(divB), 4)
	wantFloat(t, "div c height", boxHeight(divC), 6)
	wantFloat(t, "article height", boxHeight(article), 10)
}

func TestGridBorder(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-rows: auto 1fr;
          grid-template-columns: auto 1fr;
          line-height: 1;
          width: 14px;
        }
      </style>
      <article>
        <div style="border: 1px solid">a</div> <div>b</div>
        <div>c</div> <div style="border: 2px solid">d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	requireEqual(t, "x", posX(divA), posX(divC), divC.Base().PaddingBoxX(), 0)
	wantFloat(t, "div a padding x", divA.Base().PaddingBoxX(), 1)
	requireEqual(t, "x", posX(divB), divB.Base().PaddingBoxX(), posX(divD), 4)
	wantFloat(t, "div d padding x", divD.Base().PaddingBoxX(), 6)
	wantFloat(t, "div a width", boxWidth(divA), 2)
	wantFloat(t, "div b width", boxWidth(divB), 10)
	wantFloat(t, "div c width", boxWidth(divC), 4)
	wantFloat(t, "div d width", boxWidth(divD), 6)
	wantFloat(t, "article width", boxWidth(article), 14)
	requireEqual(t, "y", posY(divA), posY(divB), divB.Base().PaddingBoxY(), 0)
	wantFloat(t, "div a padding y", divA.Base().PaddingBoxY(), 1)
	requireEqual(t, "y", posY(divC), divC.Base().PaddingBoxY(), posY(divD), 4)
	wantFloat(t, "div d padding y", divD.Base().PaddingBoxY(), 6)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divD), 2)
	wantFloat(t, "div b height", boxHeight(divB), 4)
	wantFloat(t, "div c height", boxHeight(divC), 6)
	wantFloat(t, "article height", boxHeight(article), 10)
}

func TestGridBorderBox(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-rows: auto 1fr;
          grid-template-columns: auto 1fr;
          line-height: 1;
          width: 14px;
        }
        div { box-sizing: border-box }
      </style>
      <article>
        <div style="border: 1px solid; width: 7px">a</div> <div>b</div>
        <div>c</div> <div style="padding: 2px; height: 7px">d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	requireEqual(t, "x", posX(divA), posX(divC), divC.Base().PaddingBoxX(), 0)
	wantFloat(t, "div a padding x", divA.Base().PaddingBoxX(), 1)
	requireEqual(t, "x", posX(divB), divB.Base().PaddingBoxX(), posX(divD), 7)
	wantFloat(t, "div d content x", divD.Base().ContentBoxX(), 9)
	wantFloat(t, "div a width", boxWidth(divA), 5)
	wantFloat(t, "div b width", boxWidth(divB), 7)
	wantFloat(t, "div c width", boxWidth(divC), 7)
	wantFloat(t, "div d width", boxWidth(divD), 3)
	wantFloat(t, "article width", boxWidth(article), 14)
	requireEqual(t, "y", posY(divA), posY(divB), divB.Base().PaddingBoxY(), 0)
	wantFloat(t, "div a padding y", divA.Base().PaddingBoxY(), 1)
	requireEqual(t, "y", posY(divC), divC.Base().PaddingBoxY(), posY(divD), 4)
	wantFloat(t, "div d content y", divD.Base().ContentBoxY(), 6)
	wantFloat(t, "div a height", boxHeight(divA), 2)
	wantFloat(t, "div b height", boxHeight(divB), 4)
	wantFloat(t, "div c height", boxHeight(divC), 7)
	wantFloat(t, "div d height", boxHeight(divD), 3)
	wantFloat(t, "article height", boxHeight(article), 11)
}

func TestGridItemBorderBox(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <style>
        @page { size: 50px }
      </style>
      <article style="display: grid">
        <section style="box-sizing: border-box; padding: 5px">
          <div>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	section := expectChildren(t, article, 1)[0]
	wantFloat(t, "section margin width", section.Base().MarginWidth(), 50)
	wantFloat(t, "section width", boxWidth(section), 40)
	wantFloat(t, "section x", posX(section), 0)
	wantFloat(t, "section y", posY(section), 0)
	div := expectChildren(t, section, 1)[0]
	wantFloat(t, "div width", boxWidth(div), 40)
	wantFloat(t, "div margin width", div.Base().MarginWidth(), 40)
	wantFloat(t, "div x", posX(div), 5)
	wantFloat(t, "div y", posY(div), 5)
}

func TestGridBorderSplit(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 5px }
        body { font: 2px / 1 testfont }
      </style>
      <article style="display: grid; border-top: 1px solid; border-bottom: 1px solid;
                      margin: 1px 0; padding: 1px 0">
        <div>a<br>b</div>
      </article>
    `)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(pages))
	}
	html, body := pageBody(t, pages[0])
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article border top", article.Base().BorderTopWidth, 1)
	wantFloat(t, "article border bottom", article.Base().BorderBottomWidth, 0)
	wantFloat(t, "article margin height", article.Base().MarginHeight(), 5)
	section := expectChildren(t, article, 1)[0]
	wantFloat(t, "section x", posX(section), 0)
	wantFloat(t, "section y", posY(section), 3)
	wantFloat(t, "section width", boxWidth(section), boxWidth(html))
	wantFloat(t, "section height", boxHeight(section), 2)

	html, body = pageBody(t, pages[1])
	article = expectChildren(t, body, 1)[0]
	wantFloat(t, "article border top", article.Base().BorderTopWidth, 0)
	wantFloat(t, "article border bottom", article.Base().BorderBottomWidth, 1)
	wantFloat(t, "article margin height", article.Base().MarginHeight(), 5)
	section = expectChildren(t, article, 1)[0]
	wantFloat(t, "section x", posX(section), 0)
	wantFloat(t, "section y", posY(section), 0)
	wantFloat(t, "section width", boxWidth(section), boxWidth(html))
	wantFloat(t, "section height", boxHeight(section), 2)
}

func TestGridCloneKeepsTopDecorationOnContinuation(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 100px; margin: 0 }
      </style>
      <article style="display: grid; grid-template-columns: 50px; border-top: 5px solid;
                      padding-top: 7px; margin-top: 3px; border-bottom: 2px solid;
                      padding-bottom: 4px; box-decoration-break: clone">
        <div style="height: 40px">a</div>
        <div style="height: 40px">b</div>
        <div style="height: 40px">c</div>
        <div style="height: 40px">d</div>
      </article>
    `)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(pages))
	}
	_, body := pageBody(t, pages[1])
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article margin top", article.Base().MarginTop.V, 3)
	wantFloat(t, "article border top", article.Base().BorderTopWidth, 5)
	wantFloat(t, "article padding top", article.Base().PaddingTop, 7)
}

func TestGridSpannedNamedLineCountsTrackSizesAsLines(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <article style="display: grid; grid-template-columns: [a] 10px [b] 10px [c];
                      grid-auto-columns: 10px">
        <div style="grid-row: 1; grid-column: auto / span c">x</div>
        <div style="grid-row: 1">y</div>
      </article>
    `)
	children := expectChildren(t, article, 2)
	wantFloat(t, "spanning item x", posX(children[0]), 10)
	wantFloat(t, "spanning item width", boxWidth(children[0]), 30)
	wantFloat(t, "next item x", posX(children[1]), 40)
	wantFloat(t, "next item width", boxWidth(children[1]), 10)
}

func TestGridMargin(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-template-rows: auto 1fr;
          grid-template-columns: auto 1fr;
          line-height: 1;
          width: 14px;
        }
      </style>
      <article>
        <div style="margin: 1px">a</div> <div>b</div>
        <div>c</div> <div style="margin: 2px">d</div>
      </article>
    `)
	kids := expectChildren(t, article, 4)
	divA, divB, divC, divD := kids[0], kids[1], kids[2], kids[3]
	requireEqual(t, "x", posX(divA), posX(divC), divC.Base().BorderBoxX(), 0)
	wantFloat(t, "div a border x", divA.Base().BorderBoxX(), 1)
	requireEqual(t, "x", posX(divB), divB.Base().BorderBoxX(), posX(divD), 4)
	wantFloat(t, "div d border x", divD.Base().BorderBoxX(), 6)
	wantFloat(t, "div a width", boxWidth(divA), 2)
	wantFloat(t, "div b width", boxWidth(divB), 10)
	wantFloat(t, "div c width", boxWidth(divC), 4)
	wantFloat(t, "div d width", boxWidth(divD), 6)
	wantFloat(t, "article width", boxWidth(article), 14)
	requireEqual(t, "y", posY(divA), posY(divB), divB.Base().BorderBoxY(), 0)
	wantFloat(t, "div a border y", divA.Base().BorderBoxY(), 1)
	requireEqual(t, "y", posY(divC), divC.Base().BorderBoxY(), posY(divD), 4)
	wantFloat(t, "div d border y", divD.Base().BorderBoxY(), 6)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divD), 2)
	wantFloat(t, "div b height", boxHeight(divB), 4)
	wantFloat(t, "div c height", boxHeight(divC), 6)
	wantFloat(t, "article height", boxHeight(article), 10)
}

func TestGridItemMargin(t *testing.T) {
	// Auto margins on grid items are not asserted yet.
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article { display: grid }
        div { margin: auto }
      </style>
      <article>
        <div>a</div>
        <div>b</div>
      </article>
    `)
	expectChildren(t, article, 2)
}

func TestGridAutoFlowColumn(t *testing.T) {
	noLogs(t)
	html, article := gridPage(t, `
      <article style="display: grid; grid-auto-flow: column">
        <div>a</div>
        <div>a</div>
        <div>a</div>
      </article>
    `)
	kids := expectChildren(t, article, 3)
	divA, divB, divC := kids[0], kids[1], kids[2]
	if !(posX(divA) < posX(divB) && posX(divB) < posX(divC)) {
		t.Fatalf("columns are not placed left to right: x = %v, %v, %v", posX(divA), posX(divB), posX(divC))
	}
	requireEqual(t, "y", posY(divA), posY(divB), posY(divC), 0)
	requireEqual(t, "width", boxWidth(divA), boxWidth(divB), boxWidth(divC))
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), boxHeight(html), boxHeight(article))
}

func TestGridTemplateAreasExtraSpanColumnDense(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          grid-auto-flow: column dense;
          grid-template-areas: 'a . b' 'c d d';
          line-height: 1;
          width: 12px;
        }
      </style>
      <article>
        <div style="grid-area: a">a</div>
        <div style="grid-area: b">b</div>
        <div style="grid-area: c">c</div>
        <div style="grid-area: d">d</div>
        <div style="grid-row: span 2">e</div>
        <div>f</div>
      </article>
    `)
	kids := expectChildren(t, article, 6)
	divA, divB, divC, divD, divE, divF := kids[0], kids[1], kids[2], kids[3], kids[4], kids[5]
	requireEqual(t, "x", posX(divA), posX(divC), 0)
	requireEqual(t, "x", posX(divD), posX(divF), 3)
	wantFloat(t, "div b x", posX(divB), 6)
	wantFloat(t, "div e x", posX(divE), 9)
	requireEqual(t, "y", posY(divA), posY(divB), posY(divE), posY(divF), 0)
	requireEqual(t, "y", posY(divC), posY(divD), 2)
	requireEqual(t, "narrow width", boxWidth(divA), boxWidth(divB), boxWidth(divC), boxWidth(divE), boxWidth(divF), 3)
	wantFloat(t, "div d width", boxWidth(divD), 6)
	requireEqual(t, "height", boxHeight(divA), boxHeight(divB), boxHeight(divC), boxHeight(divD), boxHeight(divF), 2)
	wantFloat(t, "div e height", boxHeight(divE), 4)
	wantFloat(t, "article height", boxHeight(article), 4)
	wantFloat(t, "article width", boxWidth(article), 12)
}

func TestGridGapExplicitGridColumn(t *testing.T) {
	// A grid-column of a single line places the item in the first column.
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          font-family: testfont;
          font-size: 2px;
          gap: 2px;
          grid-template-columns: 1fr;
          line-height: 1;
          width: 12px;
        }
      </style>
      <article>
        <div>a</div>
        <div style="grid-column: 1">b</div>
      </article>
    `)
	kids := expectChildren(t, article, 2)
	divA, divB := kids[0], kids[1]
	requireEqual(t, "x", posX(divA), posX(divB), 0)
	wantFloat(t, "div a y", posY(divA), 0)
	wantFloat(t, "div b y", posY(divB), 4)
	wantFloat(t, "article height", boxHeight(article), 6)
	wantFloat(t, "article width", boxWidth(article), 12)
}

// gridBreakSection returns the only child of a page body.
func gridBreakSection(t *testing.T, page *boxes.PageBox) boxes.Box {
	t.Helper()
	_, body := pageBody(t, page)
	return expectChildren(t, body, 1)[0]
}

func wantClose(t testing.TB, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9*math.Max(1, math.Abs(want)) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func gridPages(t *testing.T, n int, source string) []*boxes.PageBox {
	t.Helper()
	pages := paginate(t, source)
	if len(pages) != n {
		t.Fatalf("pages = %d, want %d", len(pages), n)
	}
	return pages
}

// lineTexts checks the first text of each line of div.
func lineTexts(t *testing.T, div boxes.Box, want ...string) {
	t.Helper()
	lines := expectChildren(t, div, len(want))
	for i, line := range lines {
		if got := firstText(t, line); got != want[i] {
			t.Fatalf("line %d = %q, want %q", i, got, want[i])
		}
	}
}

const gridBreakStyle = `
      <style>
        @page { size: 10px 11px }
        body { font: 2px / 1 testfont }
        section { display: grid; grid-template-columns: 1fr 1fr }
      </style>`

// checkGridBreakFirstPage checks the first page shared by the break tests
// with two columns, three short rows and a fourth row of height five.
func checkGridBreakFirstPage(t *testing.T, page *boxes.PageBox) {
	t.Helper()
	section := gridBreakSection(t, page)
	wantFloat(t, "section height", boxHeight(section), 11)
	d := expectChildren(t, section, 8)
	requireEqual(t, "left x", posX(d[0]), posX(d[2]), posX(d[4]), posX(d[6]), 0)
	requireEqual(t, "right x", posX(d[1]), posX(d[3]), posX(d[5]), posX(d[7]), 5)
	requireEqual(t, "row 1 y", posY(d[0]), posY(d[1]), 0)
	requireEqual(t, "row 1 height", boxHeight(d[0]), boxHeight(d[1]), 2)
	requireEqual(t, "row 2 y", posY(d[2]), posY(d[3]), 2)
	requireEqual(t, "row 2 height", boxHeight(d[2]), boxHeight(d[3]), 2)
	requireEqual(t, "row 3 y", posY(d[4]), posY(d[5]), 4)
	requireEqual(t, "row 3 height", boxHeight(d[4]), boxHeight(d[5]), 2)
	requireEqual(t, "row 4 y", posY(d[6]), posY(d[7]), 6)
	requireEqual(t, "row 4 height", boxHeight(d[6]), boxHeight(d[7]), 5)
	lineTexts(t, d[6], "7a", "7b")
	lineTexts(t, d[7], "8")
}

// checkGridBreakSecondPage checks the continuation of the break tests.
func checkGridBreakSecondPage(t *testing.T, page *boxes.PageBox) []boxes.Box {
	t.Helper()
	section := gridBreakSection(t, page)
	wantFloat(t, "section height", boxHeight(section), 4)
	d := expectChildren(t, section, 4)
	requireEqual(t, "left x", posX(d[0]), posX(d[2]), 0)
	requireEqual(t, "right x", posX(d[1]), posX(d[3]), 5)
	requireEqual(t, "row 1 y", posY(d[0]), posY(d[1]), 0)
	requireEqual(t, "row 2 y", posY(d[2]), posY(d[3]), 2)
	requireEqual(t, "heights", boxHeight(d[0]), boxHeight(d[1]), boxHeight(d[2]), boxHeight(d[3]), 2)
	lineTexts(t, d[0], "7c")
	expectChildren(t, d[1], 0)
	return d
}

func TestGridBreak(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, gridBreakStyle+`
      <section>
        <div>1</div>
        <div>2</div>
        <div>3</div>
        <div>4</div>
        <div>5</div>
        <div>6</div>
        <div>7a<br>7b<br>7c</div>
        <div>8</div>
        <div>9</div>
        <div>10</div>
      </section>
    `)
	checkGridBreakFirstPage(t, pages[0])
	checkGridBreakSecondPage(t, pages[1])
}

func TestGridBreakOrderNegative(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, gridBreakStyle+`
      <section>
        <div>3</div>
        <div>4</div>
        <div>5</div>
        <div>6</div>
        <div>7a<br>7b<br>7c</div>
        <div>8</div>
        <div>9</div>
        <div>10</div>
        <div style="order: -2">1</div>
        <div style="order: -1">2</div>
      </section>
    `)
	checkGridBreakFirstPage(t, pages[0])
	checkGridBreakSecondPage(t, pages[1])
}

func TestGridBreakOrderPositive(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, gridBreakStyle+`
      <section>
        <div>1</div>
        <div>2</div>
        <div style="order: 9">9</div>
        <div style="order: 10">10</div>
        <div>3</div>
        <div>4</div>
        <div>5</div>
        <div>6</div>
        <div>7a<br>7b<br>7c</div>
        <div>8</div>
      </section>
    `)
	checkGridBreakFirstPage(t, pages[0])
	d := checkGridBreakSecondPage(t, pages[1])
	lineTexts(t, d[2], "9")
	lineTexts(t, d[3], "10")
}

func TestGridBreakBorder(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, `
      <style>
        @page { size: 12px 18px }
        body { font: 2px / 1 testfont }
        section { display: grid; grid-template-columns: 1fr 1fr }
        div { border: 1px solid }
      </style>
      <section>
        <div>1</div>
        <div>2</div>
        <div>3</div>
        <div>4</div>
        <div>5</div>
        <div>6</div>
        <div>7a<br>7b<br>7c</div>
        <div>8</div>
        <div>9</div>
        <div>10</div>
      </section>
    `)
	section := gridBreakSection(t, pages[0])
	wantFloat(t, "section height", boxHeight(section), 18)
	d := expectChildren(t, section, 8)
	for i, div := range d {
		b := div.Base()
		wantFloat(t, "border top", b.BorderTopWidth, 1)
		wantFloat(t, "border left", b.BorderLeftWidth, 1)
		wantFloat(t, "border right", b.BorderRightWidth, 1)
		want := 1.0
		if i >= 6 {
			want = 0
		}
		wantFloat(t, "border bottom", b.BorderBottomWidth, want)
	}
	requireEqual(t, "left x", posX(d[0]), posX(d[2]), posX(d[4]), posX(d[6]), 0)
	requireEqual(t, "right x", posX(d[1]), posX(d[3]), posX(d[5]), posX(d[7]), 6)
	requireEqual(t, "row 1 y", posY(d[0]), posY(d[1]), 0)
	requireEqual(t, "row 1 height", boxHeight(d[0]), boxHeight(d[1]), 2)
	requireEqual(t, "row 1 width", boxWidth(d[0]), boxWidth(d[1]), 4)
	requireEqual(t, "row 2 y", posY(d[2]), posY(d[3]), 4)
	requireEqual(t, "row 2 height", boxHeight(d[2]), boxHeight(d[3]), 2)
	requireEqual(t, "row 3 y", posY(d[4]), posY(d[5]), 8)
	requireEqual(t, "row 3 height", boxHeight(d[4]), boxHeight(d[5]), 2)
	requireEqual(t, "row 4 y", posY(d[6]), posY(d[7]), 12)
	requireEqual(t, "row 4 height", boxHeight(d[6]), boxHeight(d[7]), 5)
	lineTexts(t, d[6], "7a", "7b")
	lineTexts(t, d[7], "8")

	section = gridBreakSection(t, pages[1])
	d = expectChildren(t, section, 4)
	for i, div := range d {
		b := div.Base()
		wantFloat(t, "border bottom", b.BorderBottomWidth, 1)
		wantFloat(t, "border left", b.BorderLeftWidth, 1)
		wantFloat(t, "border right", b.BorderRightWidth, 1)
		want := 1.0
		if i < 2 {
			want = 0
		}
		wantFloat(t, "border top", b.BorderTopWidth, want)
	}
	requireEqual(t, "left x", posX(d[0]), posX(d[2]), 0)
	requireEqual(t, "right x", posX(d[1]), posX(d[3]), 6)
	requireEqual(t, "row 1 y", posY(d[0]), posY(d[1]), 0)
	requireEqual(t, "row 2 y", posY(d[2]), posY(d[3]), 3)
	requireEqual(t, "heights", boxHeight(d[0]), boxHeight(d[1]), boxHeight(d[2]), boxHeight(d[3]), 2)
	requireEqual(t, "widths", boxWidth(d[0]), boxWidth(d[1]), boxWidth(d[2]), boxWidth(d[3]), 4)
	lineTexts(t, d[0], "7c")
	expectChildren(t, d[1], 0)
}

func TestGridBreakMultiple(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 3, gridBreakStyle+`
      <section>
        <div>1</div>
        <div>2</div>
        <div>3</div>
        <div>4</div>
        <div>5</div>
        <div>6</div>
        <div>7a<br>7b<br>7c<br>7d<br>7e<br>7f<br>7g<br>7h</div>
        <div>8</div>
        <div>9</div>
        <div>10</div>
      </section>
    `)
	checkGridBreakFirstPage(t, pages[0])

	section := gridBreakSection(t, pages[1])
	wantFloat(t, "section height", boxHeight(section), 11)
	d := expectChildren(t, section, 2)
	wantFloat(t, "div 7 x", posX(d[0]), 0)
	wantFloat(t, "div 8 x", posX(d[1]), 5)
	requireEqual(t, "heights", boxHeight(d[0]), boxHeight(d[1]), 11)
	lineTexts(t, d[0], "7c", "7d", "7e", "7f", "7g")
	expectChildren(t, d[1], 0)

	section = gridBreakSection(t, pages[2])
	wantFloat(t, "section height", boxHeight(section), 4)
	d = expectChildren(t, section, 4)
	requireEqual(t, "left x", posX(d[0]), posX(d[2]), 0)
	requireEqual(t, "right x", posX(d[1]), posX(d[3]), 5)
	requireEqual(t, "row 1 y", posY(d[0]), posY(d[1]), 0)
	requireEqual(t, "row 2 y", posY(d[2]), posY(d[3]), 2)
	requireEqual(t, "heights", boxHeight(d[0]), boxHeight(d[1]), boxHeight(d[2]), boxHeight(d[3]), 2)
	lineTexts(t, d[0], "7h")
	expectChildren(t, d[1], 0)
}

func TestGridBreakSpan(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, gridBreakStyle+`
      <section>
        <div>1</div>
        <div>2</div>
        <div>3</div>
        <div>4</div>
        <div>5</div>
        <div>6</div>
        <div style="grid-row: span 3">7a<br>7b<br>7c<br>7d</div>
        <div>8</div>
        <div>9</div>
        <div>10</div>
        <div>11</div>
        <div>12</div>
      </section>
    `)
	section := gridBreakSection(t, pages[0])
	wantFloat(t, "section height", boxHeight(section), 11)
	d := expectChildren(t, section, 9)
	requireEqual(t, "left x", posX(d[0]), posX(d[2]), posX(d[4]), posX(d[6]), 0)
	requireEqual(t, "right x", posX(d[1]), posX(d[3]), posX(d[5]), posX(d[7]), 5)
	requireEqual(t, "row 1 y", posY(d[0]), posY(d[1]), 0)
	requireEqual(t, "row 1 height", boxHeight(d[0]), boxHeight(d[1]), 2)
	requireEqual(t, "row 2 y", posY(d[2]), posY(d[3]), 2)
	requireEqual(t, "row 2 height", boxHeight(d[2]), boxHeight(d[3]), 2)
	requireEqual(t, "row 3 y", posY(d[4]), posY(d[5]), 4)
	requireEqual(t, "row 3 height", boxHeight(d[4]), boxHeight(d[5]), 2)
	requireEqual(t, "row 4 y", posY(d[6]), posY(d[7]), 6)
	wantFloat(t, "div 7 height", boxHeight(d[6]), 5)
	wantClose(t, "div 8 height", boxHeight(d[7]), 8.0/3)
	wantClose(t, "div 9 height", boxHeight(d[8]), 7.0/3)
	lineTexts(t, d[6], "7a", "7b")
	lineTexts(t, d[7], "8")
	lineTexts(t, d[8], "9")
	div8 := d[7]

	section = gridBreakSection(t, pages[1])
	wantClose(t, "section height", boxHeight(section), 6)
	e := expectChildren(t, section, 5)
	div7, div9, div10, div11, div12 := e[0], e[1], e[2], e[3], e[4]
	wantFloat(t, "div 7 x", posX(div7), 0)
	wantFloat(t, "div 8 x", posX(div8), 5)
	wantFloat(t, "div 7 height", boxHeight(div7), 4)
	lineTexts(t, div7, "7c", "7d")
	expectChildren(t, div9, 0)
	wantFloat(t, "div 10 x", posX(div10), 5)
	wantClose(t, "div 10 y", posY(div10), 4.0/3)
	lineTexts(t, div10, "10")
	wantFloat(t, "div 11 x", posX(div11), 0)
	wantFloat(t, "div 12 x", posX(div12), 5)
	requireEqual(t, "div 11 and 12 y", posY(div11), posY(div12))
	wantClose(t, "div 11 y", posY(div11), 4)
	lineTexts(t, div11, "11")
	lineTexts(t, div12, "12")
}

// checkGridBreakAvoid checks the pages of the item avoid tests.
func checkGridBreakAvoid(t *testing.T, pages []*boxes.PageBox) {
	t.Helper()
	section := gridBreakSection(t, pages[0])
	wantFloat(t, "section height", boxHeight(section), 11)
	d := expectChildren(t, section, 6)
	requireEqual(t, "left x", posX(d[0]), posX(d[2]), posX(d[4]), 0)
	requireEqual(t, "right x", posX(d[1]), posX(d[3]), posX(d[5]), 5)
	requireEqual(t, "row 1 y", posY(d[0]), posY(d[1]), 0)
	requireEqual(t, "row 1 height", boxHeight(d[0]), boxHeight(d[1]), 2)
	requireEqual(t, "row 2 y", posY(d[2]), posY(d[3]), 2)
	requireEqual(t, "row 2 height", boxHeight(d[2]), boxHeight(d[3]), 2)
	requireEqual(t, "row 3 y", posY(d[4]), posY(d[5]), 4)
	requireEqual(t, "row 3 height", boxHeight(d[4]), boxHeight(d[5]), 2)

	section = gridBreakSection(t, pages[1])
	wantFloat(t, "section height", boxHeight(section), 8)
	d = expectChildren(t, section, 4)
	requireEqual(t, "left x", posX(d[0]), posX(d[2]), 0)
	requireEqual(t, "right x", posX(d[1]), posX(d[3]), 5)
	requireEqual(t, "row 1 y", posY(d[0]), posY(d[1]), 0)
	requireEqual(t, "row 2 y", posY(d[2]), posY(d[3]), 6)
	requireEqual(t, "row 1 height", boxHeight(d[0]), boxHeight(d[1]), 6)
	requireEqual(t, "row 2 height", boxHeight(d[2]), boxHeight(d[3]), 2)
	expectChildren(t, d[0], 3)
	expectChildren(t, d[1], 1)
}

func TestGridBreakItemAvoid(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, gridBreakStyle+`
      <section>
        <div>1</div>
        <div>2</div>
        <div>3</div>
        <div>4</div>
        <div>5</div>
        <div>6</div>
        <div>7a<br>7b<br>7c</div>
        <div style="break-inside: avoid">8</div>
        <div>9</div>
        <div>10</div>
      </section>
    `)
	checkGridBreakAvoid(t, pages)
}

func TestGridBreakItemAvoidAuto(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, gridBreakStyle+`
      <section>
        <div>1</div>
        <div>2</div>
        <div>3</div>
        <div>4</div>
        <div>5</div>
        <div>6</div>
        <div style="break-inside: avoid">7a<br>7b<br>7c</div>
        <div style="break-inside: auto">8</div>
        <div>9</div>
        <div>10</div>
      </section>
    `)
	checkGridBreakAvoid(t, pages)
}

func TestGridBreakContainer(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, gridBreakStyle+`
      <p>1<br>2<br>3<br>4</p>
      <section style="break-inside: avoid">
        <div>5</div>
        <div>6</div>
        <div>7</div>
        <div>8</div>
        <div>9</div>
        <div>10</div>
      </section>
    `)
	p := gridBreakSection(t, pages[0])
	expectChildren(t, p, 4)
	section := gridBreakSection(t, pages[1])
	expectChildren(t, section, 6)
}

func TestGridBottomPage(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, `
      <style>
        @page { size: 10px }
        body { font: 2px / 1 testfont }
        section { display: grid; grid-template-columns: 1fr 1fr }
      </style>
      <div style="height: 9px"></div>
      <section>
        <div>1</div>
        <div>2</div>
      </section>
    `)
	gridBreakSection(t, pages[0])
	gridBreakSection(t, pages[1])
}

func TestGridInGrid(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, `
      <style>
        @page { size: 10px }
        body { font: 2px / 1 testfont }
        section { display: grid; grid-template-columns: 1fr 1fr }
      </style>
      <div style="height: 7px"></div>
      <section>
        <section>
          <div>1 2</div>
          <div>3 4</div>
        </section>
        <section>
          <div>5 6</div>
          <div>7 8</div>
        </section>
      </section>
    `)
	_, body := pageBody(t, pages[0])
	top := expectChildren(t, body, 2)
	subsections := expectChildren(t, top[1], 2)
	for i, want := range [][2]string{{"1", "3"}, {"5", "7"}} {
		items := expectChildren(t, subsections[i], 2)
		for j, item := range items {
			if got := textAt(t, item, 0, 0); got != want[j] {
				t.Fatalf("page 1 item %d.%d = %q, want %q", i, j, got, want[j])
			}
		}
	}

	section := gridBreakSection(t, pages[1])
	subsections = expectChildren(t, section, 2)
	for i, want := range [][2]string{{"2", "4"}, {"6", "8"}} {
		items := expectChildren(t, subsections[i], 2)
		for j, item := range items {
			if got := textAt(t, item, 0, 0); got != want[j] {
				t.Fatalf("page 2 item %d.%d = %q, want %q", i, j, got, want[j])
			}
		}
	}
}

func TestGridInFlexAfterFullHeight(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, `
      <style>
        @page { size: 10px }
      </style>
      <div style="height: 15px"></div>
      <div style="display: flex; flex-direction: column">
        <div style="display: grid">
          <div></div>
        </div>
      </div>
    `)
	div := gridBreakSection(t, pages[0])
	expectChildren(t, div, 0)

	flex := gridBreakSection(t, pages[1])
	grid := expectChildren(t, flex, 1)[0]
	item := expectChildren(t, grid, 1)[0]
	expectChildren(t, item, 0)
}

func TestGridInColumns(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 12cm }
        section { height: 10cm }
      </style>
      <div style="columns: 2">
        <div style="display: grid">
          <div>
            <section></section>
            <section></section>
            <section></section>
          </div>
        </div>
      </div>
    `)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(pages))
	}
	for i, want := range [][2]int{{1, 1}, {1, 0}} {
		_, body := pageBody(t, pages[i])
		div := expectChildren(t, body, 1)[0]
		columns := expectChildren(t, div, 2)
		expectChildren(t, expectChildren(t, columns[0], 1)[0], want[0])
		expectChildren(t, expectChildren(t, columns[1], 1)[0], want[1])
	}
}

func TestGridInColumnsWithBreak(t *testing.T) {
	noLogs(t)
	t.Skip("not supported: a grid broken in a column leaves an empty fragment on a third page")
	pages := paginate(t, `
      <style>
        @page { size: 12px }
        section { height: 4px }
      </style>
      <div style="columns: 1">
        <div style="display: grid; margin-top: 6px">
          <div>
            <section></section>
            <section></section>
            <section></section>
          </div>
        </div>
      </div>
    `)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(pages))
	}
	_, body := pageBody(t, pages[0])
	div := expectChildren(t, body, 1)[0]
	column := expectChildren(t, div, 1)[0]
	grid := expectChildren(t, column, 1)[0]
	section1 := expectChildren(t, grid, 1)[0]
	wantFloat(t, "section1 y", posY(section1), 6)

	_, body = pageBody(t, pages[1])
	div = expectChildren(t, body, 1)[0]
	column = expectChildren(t, div, 1)[0]
	grid = expectChildren(t, column, 1)[0]
	sections := expectChildren(t, grid, 2)
	wantFloat(t, "section2 y", posY(sections[0]), 0)
	wantFloat(t, "section3 y", posY(sections[1]), 4)
}

func TestGridJustifyContentCenter(t *testing.T) {
	_, article := gridPage(t, `
      <style>
        article { display: grid; width: 100px; grid-template-columns: 20px 30px;
                  justify-content: center }
        div { height: 10px }
      </style>
      <article><div></div><div></div></article>
    `)
	children := expectChildren(t, article, 2)
	wantFloat(t, "first column x", posX(children[0])-posX(article), 25)
	wantFloat(t, "first column width", boxWidth(children[0]), 20)
	wantFloat(t, "second column x", posX(children[1])-posX(article), 45)
	wantFloat(t, "second column width", boxWidth(children[1]), 30)
}

func TestGridAlignContentCenter(t *testing.T) {
	_, article := gridPage(t, `
      <style>
        article { display: grid; height: 100px; grid-template-rows: 20px 30px;
                  align-content: center }
        div { width: 10px }
      </style>
      <article><div></div><div></div></article>
    `)
	children := expectChildren(t, article, 2)
	wantFloat(t, "first row y", posY(children[0])-posY(article), 25)
	wantFloat(t, "first row height", boxHeight(children[0]), 20)
	wantFloat(t, "second row y", posY(children[1])-posY(article), 45)
	wantFloat(t, "second row height", boxHeight(children[1]), 30)
}

func TestGridItemsInheritTheGridDirection(t *testing.T) {
	_, article := gridPage(t, `
      <style>@page { size: 200px }</style>
      <article style="display: grid; direction: rtl; width: 100px; grid-template-columns: 100px">
        <div style="width: 10px; margin: 0 5px; justify-self: start; height: 5px"></div>
      </article>
    `)
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "item x", posX(div)-posX(article), 80)
}

func TestGridAbsoluteBreakInsideAvoid(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        @page { size: 5px }
        body { font: 2px / 1 testfont }
      </style>
      <article style="display: grid; position: absolute; break-inside: avoid">
        <div>a</div><div>b</div><div>c</div>
      </article>
    `)
	wantFloat(t, "article x", posX(article), 0)
	wantFloat(t, "article y", posY(article), 0)
	wantFloat(t, "article height", boxHeight(article), 5)
	expectChildren(t, article, 2)
}

func TestGridSplitFloatChild(t *testing.T) {
	noLogs(t)
	pages := gridPages(t, 2, `
      <style>
        @page { size: 4px 5px }
        body { font: 2px / 1 testfont }
      </style>
      <div>a</div>
      <article style="display: grid; grid-template-columns: 2px 2px">
        <div><span style="float: right">b</span></div>
        <div style="break-inside: avoid">c<br>c</div>
      </article>
    `)
	_, body := pageBody(t, pages[0])
	expectChildren(t, body, 1)
	_, body = pageBody(t, pages[1])
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article x", posX(article), 0)
	wantFloat(t, "article y", posY(article), 0)
	wantFloat(t, "article height", boxHeight(article), 4)
	expectChildren(t, article, 2)
}

func TestGridTrackSizingFunctionColumns(t *testing.T) {
	for _, tc := range []struct {
		value string
		width float64
	}{
		{"minmax(auto, auto)", 20},
		{"minmax(0, auto)", 20},
		{"minmax(1px, auto)", 20},
		{"minmax(10px, auto)", 20},
		{"minmax(auto, 10px)", 10},
		{"minmax(auto, 30px)", 20},
		{"minmax(10px, 10px)", 10},
		{"minmax(30px, 30px)", 30},
		{"1px", 1},
		{"30px", 30},
		{"minmax(0, 1px)", 1},
	} {
		t.Run(tc.value, func(t *testing.T) {
			noLogs(t)
			_, article := gridPage(t, `
      <style>
        @page { size: 20px }
        body { font: 2px / 1 testfont }
        article { display: grid; grid-auto-columns: `+tc.value+` }
      </style>
      <article style="display: grid">
        <div>ab</div>
      </article>
    `)
			div := expectChildren(t, article, 1)[0]
			wantFloat(t, "div width", boxWidth(div), tc.width)
		})
	}
}

func TestGridTrackSizingFunctionRows(t *testing.T) {
	for _, tc := range []struct {
		value  string
		height float64
	}{
		{"minmax(auto, auto)", 2},
		{"minmax(0, auto)", 2},
		{"minmax(1px, auto)", 2},
		{"minmax(10px, auto)", 10},
		{"minmax(auto, 1px)", 1},
		{"minmax(auto, 10px)", 10},
		{"minmax(1px, 1px)", 1},
		{"minmax(10px, 10px)", 10},
		{"1px", 1},
		{"10px", 10},
		{"minmax(0, 1px)", 1},
	} {
		t.Run(tc.value, func(t *testing.T) {
			noLogs(t)
			_, article := gridPage(t, `
      <style>
        @page { size: 20px }
        body { font: 2px / 1 testfont }
        article { display: grid; grid-auto-rows: `+tc.value+` }
      </style>
      <article style="display: grid">
        <div>ab</div>
      </article>
    `)
			div := expectChildren(t, article, 1)[0]
			wantFloat(t, "div height", boxHeight(div), tc.height)
		})
	}
}

func TestGridItemSpanningMinmaxAutoRows(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        @page { size: 20px }
        body { font: 2px / 1 testfont }
        article { display: grid; grid-template-columns: 5px 5px;
                  grid-auto-rows: minmax(1px, auto) }
      </style>
      <article>
        <div style="grid-row: span 2">a<br>b<br>c<br>d</div>
        <div>e</div>
        <div>f</div>
        <div style="grid-column: 1">g</div>
      </article>
    `)
	children := expectChildren(t, article, 4)
	wantFloat(t, "div g y", posY(children[3]), 8)
}
