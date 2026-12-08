package layout

import (
	"fmt"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// childAt returns the child of box at index i, failing the test if there is none.
func childAt(t testing.TB, box boxes.Box, i int) boxes.Box {
	t.Helper()
	children := boxes.ChildrenOf(unwrapPlaceholder(box))
	if i >= len(children) {
		t.Fatalf("%v has %d children, want at least %d", box, len(children), i+1)
	}
	return children[i]
}

// firstTextBox returns the first text box found by following the first
// child of each box from box downwards.
func firstTextBox(t testing.TB, box boxes.Box) *boxes.TextBox {
	t.Helper()
	for current := box; current != nil; {
		if text, ok := current.(*boxes.TextBox); ok {
			return text
		}
		children := boxes.ChildrenOf(unwrapPlaceholder(current))
		if len(children) == 0 {
			break
		}
		current = children[0]
	}
	t.Fatalf("no text found in %v", box)
	return nil
}

// firstText returns the text of the first text box under box.
func firstText(t testing.TB, box boxes.Box) string {
	t.Helper()
	return firstTextBox(t, box).Text
}

// expectText fails the test unless the first text under box is want.
func expectText(t testing.TB, box boxes.Box, want string) {
	t.Helper()
	if got := firstText(t, box); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// wantFloat fails the test unless got equals want.
func wantFloat(t testing.TB, name string, got, want float64) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

// requireEqual fails the test unless every value equals the first one.
func requireEqual(t testing.TB, name string, values ...float64) {
	t.Helper()
	for _, v := range values[1:] {
		if v != values[0] {
			t.Fatalf("%s values = %v, want all equal", name, values)
		}
	}
}

// requireIncreasing fails the test unless the values strictly increase.
func requireIncreasing(t testing.TB, name string, values ...float64) {
	t.Helper()
	for i := 1; i < len(values); i++ {
		if !(values[i-1] < values[i]) {
			t.Fatalf("%s values = %v, want strictly increasing", name, values)
		}
	}
}

// requireDecreasing fails the test unless the values strictly decrease.
func requireDecreasing(t testing.TB, name string, values ...float64) {
	t.Helper()
	for i := 1; i < len(values); i++ {
		if !(values[i-1] > values[i]) {
			t.Fatalf("%s values = %v, want strictly decreasing", name, values)
		}
	}
}

func TestFlexDirectionRow(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	wantFloat(t, "x of first item", div1.Base().PositionX, article.Base().PositionX)
	requireIncreasing(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX)
}

func TestFlexDirectionRowMaxWidth(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; max-width: 100px">
        <div></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article width", article.Base().Width.V, 100)
}

func TestFlexDirectionRowMinHeight(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; min-height: 100px">
        <div></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article height", article.Base().Height.V, 100)
}

func TestFlexDirectionRowRTL(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; direction: rtl">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	wantFloat(t, "right edge of first item", div1.Base().PositionX+div1.Base().Width.V,
		article.Base().PositionX+article.Base().Width.V)
	requireDecreasing(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX)
}

func TestFlexDirectionRowRTLGap(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; direction: rtl; gap: 10px">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	wantFloat(t, "right edge of first item", div1.Base().PositionX+div1.Base().Width.V,
		article.Base().PositionX+article.Base().Width.V)
	wantFloat(t, "gap between first and second", div1.Base().PositionX, div2.Base().PositionX+div2.Base().Width.V+10)
	wantFloat(t, "gap between second and third", div2.Base().PositionX, div3.Base().PositionX+div3.Base().Width.V+10)
}

func TestFlexDirectionRowRTLGapMultiline(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-wrap: wrap; direction: rtl;
                      gap: 10px; width: 75px">
        <div style="width: 30px; height: 40px">A</div>
        <div style="width: 30px; height: 40px">B</div>
        <div style="width: 30px; height: 40px">C</div>
        <div style="width: 30px; height: 40px">D</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 4)
	div1, div2, div3, div4 := kids[0], kids[1], kids[2], kids[3]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	expectText(t, div4, "D")
	wantFloat(t, "article width", article.Base().Width.V, 75)
	requireEqual(t, "first row y", div1.Base().PositionY, div2.Base().PositionY, article.Base().PositionY)
	requireEqual(t, "second row y", div3.Base().PositionY, div4.Base().PositionY, article.Base().PositionY+40+10)
	right := article.Base().PositionX + article.Base().Width.V
	requireEqual(t, "first column x", div1.Base().PositionX, div3.Base().PositionX, right-30)
	requireEqual(t, "second column x", div2.Base().PositionX, div4.Base().PositionX, right-70)
}

func TestFlexDirectionRowReverse(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: row-reverse">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "C")
	expectText(t, div2, "B")
	expectText(t, div3, "A")
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	wantFloat(t, "right edge of last item", div3.Base().PositionX+div3.Base().Width.V,
		article.Base().PositionX+article.Base().Width.V)
	requireIncreasing(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX)
}

func TestFlexDirectionRowReverseRTL(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: row-reverse;
      direction: rtl">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "C")
	expectText(t, div2, "B")
	expectText(t, div3, "A")
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	wantFloat(t, "x of last item", div3.Base().PositionX, article.Base().PositionX)
	requireDecreasing(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX)
}

func TestFlexDirectionColumn(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
	wantFloat(t, "y of first item", div1.Base().PositionY, article.Base().PositionY)
	requireIncreasing(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY)
}

func TestFlexDirectionColumnMinWidth(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column; min-height: 100px">
        <div></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article height", article.Base().Height.V, 100)
}

func TestFlexDirectionColumnMaxHeight(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-flow: column wrap; max-height: 100px">
        <div style="height: 40px">A</div>
        <div style="height: 40px">B</div>
        <div style="height: 40px">C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article height", article.Base().Height.V, 100)
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	wantFloat(t, "div1 height", div1.Base().Height.V, 40)
	wantFloat(t, "div1 x", div1.Base().PositionX, 0)
	wantFloat(t, "div1 y", div1.Base().PositionY, 0)
	wantFloat(t, "div2 height", div2.Base().Height.V, 40)
	wantFloat(t, "div2 x", div2.Base().PositionX, 0)
	wantFloat(t, "div2 y", div2.Base().PositionY, 40)
	wantFloat(t, "div3 height", div3.Base().Height.V, 40)
	wantFloat(t, "div3 x", div3.Base().PositionX, div1.Base().Width.V)
	wantFloat(t, "div3 y", div3.Base().PositionY, 0)
}

func TestFlexDirectionColumnRTL(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column;
      direction: rtl">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
	wantFloat(t, "y of first item", div1.Base().PositionY, article.Base().PositionY)
	requireIncreasing(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY)
}

func TestFlexDirectionColumnReverse(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column-reverse">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "C")
	expectText(t, div2, "B")
	expectText(t, div3, "A")
	requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
	wantFloat(t, "bottom edge of last item", div3.Base().PositionY+div3.Base().Height.V,
		article.Base().PositionY+article.Base().Height.V)
	requireIncreasing(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY)
}

func TestFlexDirectionColumnReverseRTL(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column-reverse;
      direction: rtl">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "C")
	expectText(t, div2, "B")
	expectText(t, div3, "A")
	requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
	wantFloat(t, "bottom edge of last item", div3.Base().PositionY+div3.Base().Height.V,
		article.Base().PositionY+article.Base().Height.V)
	requireIncreasing(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY)
}

func TestFlexDirectionColumnBoxSizing(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <style>
        article {
          box-sizing: border-box;
          display: flex;
          flex-direction: column;
          height: 10px;
          padding-top: 5px;
          width: 10px;
        }
      </style>
      <article></article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article width", article.Base().Width.V, 10)
	wantFloat(t, "article height", article.Base().Height.V, 5)
	wantFloat(t, "article padding top", article.Base().PaddingTop, 5)
}

func TestFlexRowWrap(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-flow: wrap; width: 50px">
        <div style="width: 20px">A</div>
        <div style="width: 20px">B</div>
        <div style="width: 20px">C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, article.Base().PositionY)
	wantFloat(t, "y of third item", div3.Base().PositionY, article.Base().PositionY+div2.Base().Height.V)
	requireEqual(t, "x", div1.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
	requireIncreasing(t, "x", div1.Base().PositionX, div2.Base().PositionX)
}

func TestFlexColumnWrap(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-flow: column wrap; height: 50px">
        <div style="height: 20px">A</div>
        <div style="height: 20px">B</div>
        <div style="height: 20px">C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, article.Base().PositionX)
	wantFloat(t, "x of third item", div3.Base().PositionX, article.Base().PositionX+div2.Base().Width.V)
	requireEqual(t, "y", div1.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	requireIncreasing(t, "y", div1.Base().PositionY, div2.Base().PositionY)
}

func TestFlexRowWrapReverse(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-flow: wrap-reverse; width: 50px">
        <div style="width: 20px">A</div>
        <div style="width: 20px">B</div>
        <div style="width: 20px">C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "C")
	expectText(t, div2, "A")
	expectText(t, div3, "B")
	wantFloat(t, "y of first item", div1.Base().PositionY, article.Base().PositionY)
	requireEqual(t, "y", div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY+div1.Base().Height.V)
	requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, article.Base().PositionX)
	requireIncreasing(t, "x", div2.Base().PositionX, div3.Base().PositionX)
}

func TestFlexColumnWrapReverse(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-flow: column wrap-reverse;
                      height: 50px">
        <div style="height: 20px">A</div>
        <div style="height: 20px">B</div>
        <div style="height: 20px">C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "C")
	expectText(t, div2, "A")
	expectText(t, div3, "B")
	wantFloat(t, "x of first item", div1.Base().PositionX, article.Base().PositionX)
	requireEqual(t, "x", div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX+div1.Base().Width.V)
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, article.Base().PositionY)
	requireIncreasing(t, "y", div2.Base().PositionY, div3.Base().PositionY)
}

func TestFlexDirectionColumnFixedHeightContainer(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <section style="height: 10px">
        <article style="display: flex; flex-direction: column">
          <div>A</div>
          <div>B</div>
          <div>C</div>
        </article>
      </section>
    `))
	_, body := pageBody(t, page)
	section := expectChildren(t, body, 1)[0]
	article := expectChildren(t, section, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
	wantFloat(t, "y of first item", div1.Base().PositionY, article.Base().PositionY)
	requireIncreasing(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY)
	wantFloat(t, "section height", section.Base().Height.V, 10)
	if article.Base().Height.V <= 10 {
		t.Fatalf("article height = %v, want > 10", article.Base().Height.V)
	}
}

func TestFlexDirectionColumnFixedHeight(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column; height: 10px">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
	wantFloat(t, "y of first item", div1.Base().PositionY, article.Base().PositionY)
	requireIncreasing(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY)
	wantFloat(t, "article height", article.Base().Height.V, 10)
	if div3.Base().PositionY <= 10 {
		t.Fatalf("third item y = %v, want > 10", div3.Base().PositionY)
	}
}

func TestFlexDirectionColumnFixedHeightWrap(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column; height: 10px;
                      flex-wrap: wrap">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireIncreasing(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX)
	wantFloat(t, "y of first item", div1.Base().PositionY, article.Base().PositionY)
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	wantFloat(t, "article height", article.Base().Height.V, 10)
}

func TestFlexDirectionColumnBreak(t *testing.T) {
	// A column flex item split across pages keeps its lines in order.
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 4px 5px }
      </style>
      <article style="display: flex; flex-direction: column; font: 2px testfont">
        <div>A<br>B<br>C</div>
      </article>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, body := pageBody(t, pages[0])
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	lines := expectChildren(t, div, 2)
	expectText(t, lines[0], "A")
	expectText(t, lines[1], "B")
	wantFloat(t, "div height on first page", div.Base().Height.V, 5)
	_, body = pageBody(t, pages[1])
	article = expectChildren(t, body, 1)[0]
	div = expectChildren(t, article, 1)[0]
	lines = expectChildren(t, div, 1)
	expectText(t, lines[0], "C")
	wantFloat(t, "div height on second page", div.Base().Height.V, 2)
}

func TestFlexDirectionColumnBreakMargin(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 4px 7px }
      </style>
      <body style="font: 2px testfont">
        <p style="margin: 1px 0">a</p>
        <article style="display: flex; flex-direction: column">
          <div>A<br>B<br>C</div>
        </article>
      </body>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, body := pageBody(t, pages[0])
	kids := expectChildren(t, body, 2)
	p, article := kids[0], kids[1]
	wantFloat(t, "paragraph margin height", p.Base().MarginHeight(), 4)
	wantFloat(t, "article y", article.Base().PositionY, 4)
	div := expectChildren(t, article, 1)[0]
	lines := expectChildren(t, div, 1)
	expectText(t, lines[0], "A")
	wantFloat(t, "div height on first page", div.Base().Height.V, 3)
	_, body = pageBody(t, pages[1])
	article = expectChildren(t, body, 1)[0]
	div = expectChildren(t, article, 1)[0]
	lines = expectChildren(t, div, 2)
	expectText(t, lines[0], "B")
	expectText(t, lines[1], "C")
	wantFloat(t, "div height on second page", div.Base().Height.V, 4)
}

func TestFlexDirectionColumnBreakBorder(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 8px 7px }
        article, div { border: 1px solid black }
      </style>
      <article style="display: flex; flex-direction: column; font: 2px testfont">
        <div>A B C</div>
      </article>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, body := pageBody(t, pages[0])
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article border height on first page", article.Base().BorderHeight(), 7)
	wantFloat(t, "article border top width on first page", article.Base().BorderTopWidth, 1)
	wantFloat(t, "article border bottom width on first page", article.Base().BorderBottomWidth, 0)
	div := expectChildren(t, article, 1)[0]
	lines := expectChildren(t, div, 2)
	expectText(t, lines[0], "A")
	expectText(t, lines[1], "B")
	wantFloat(t, "div border height on first page", div.Base().BorderHeight(), 6)
	wantFloat(t, "div border top width on first page", div.Base().BorderTopWidth, 1)
	wantFloat(t, "div border bottom width on first page", div.Base().BorderBottomWidth, 0)
	_, body = pageBody(t, pages[1])
	article = expectChildren(t, body, 1)[0]
	wantFloat(t, "article border height on second page", article.Base().BorderHeight(), 4)
	wantFloat(t, "article border top width on second page", article.Base().BorderTopWidth, 0)
	wantFloat(t, "article border bottom width on second page", article.Base().BorderBottomWidth, 1)
	div = expectChildren(t, article, 1)[0]
	lines = expectChildren(t, div, 1)
	expectText(t, lines[0], "C")
	wantFloat(t, "div border height on second page", div.Base().BorderHeight(), 3)
	wantFloat(t, "div border top width on second page", div.Base().BorderTopWidth, 0)
	wantFloat(t, "div border bottom width on second page", div.Base().BorderBottomWidth, 1)
}

func TestFlexDirectionColumnBreakMultipleChildren(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 4px 5px }
      </style>
      <article style="display: flex; flex-direction: column; font: 2px testfont">
        <div>A</div>
        <div>B<br>C</div>
      </article>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, body := pageBody(t, pages[0])
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	div1, div2 := kids[0], kids[1]
	expectText(t, div1, "A")
	wantFloat(t, "div1 height", div1.Base().Height.V, 2)
	expectText(t, div2, "B")
	wantFloat(t, "div2 height", div2.Base().Height.V, 3)
	_, body = pageBody(t, pages[1])
	article = expectChildren(t, body, 1)[0]
	div2 = expectChildren(t, article, 1)[0]
	lines := expectChildren(t, div2, 1)
	expectText(t, lines[0], "C")
	wantFloat(t, "div2 height on second page", div2.Base().Height.V, 2)
}

func TestFlexItemMinWidth(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <div style="min-width: 30px">A</div>
        <div style="min-width: 50px">B</div>
        <div style="min-width: 5px">C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	wantFloat(t, "div1 x", div1.Base().PositionX, 0)
	wantFloat(t, "div1 width", div1.Base().Width.V, 30)
	wantFloat(t, "div2 x", div2.Base().PositionX, 30)
	wantFloat(t, "div2 width", div2.Base().Width.V, 50)
	wantFloat(t, "div3 x", div3.Base().PositionX, 80)
	if div3.Base().Width.V <= 5 {
		t.Fatalf("div3 width = %v, want > 5", div3.Base().Width.V)
	}
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
}

func TestFlexItemMinHeight(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <div style="min-height: 30px">A</div>
        <div style="min-height: 50px">B</div>
        <div style="min-height: 5px">C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "height", div1.Base().Height.V, div2.Base().Height.V, div3.Base().Height.V, article.Base().Height.V, 50)
}

func TestFlexAutoMargin(t *testing.T) {
	// Auto margins on a flex container without content.
	noLogs(t)
	onlyPage(t, paginate(t, `<div style="display: flex; margin: auto"><div>`))
	onlyPage(t, paginate(t, `<div style="display: flex; flex-direction: column; margin: auto"><div>`))
}

func TestFlexItemAutoMarginSized(t *testing.T) {
	// Auto margins on a sized flex item.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <style>
        div {
          margin: auto;
          display: flex;
          width: 160px;
          height: 160px;
        }
      </style>
      <article>
        <div></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	if div.Base().MarginLeft.V == 0 {
		t.Fatalf("margin left = 0, want non-zero")
	}
}

func TestFlexNoBaseline(t *testing.T) {
	// Baseline alignment on a flex container whose item has no text.
	noLogs(t)
	paginate(t, `
      <div class="refs" style="display: flex; align-items: baseline;">
        <div></div>
      </div>`)
}

func TestFlexAlignContent(t *testing.T) {
	noLogs(t)
	// align-content on a wrapping flex container.
	tests := []struct {
		align  string
		height int
		y1, y2 float64
	}{
		{"flex-start", 50, 0, 10},
		{"flex-end", 50, 30, 40},
		{"space-around", 60, 10, 40},
		{"space-between", 50, 0, 40},
		{"space-evenly", 50, 10, 30},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <style>
        article {
          align-content: %s;
          display: flex;
          flex-wrap: wrap;
          font-family: testfont;
          font-size: 10px;
          height: %dpx;
          line-height: 1;
        }
        section {
          width: 100%%;
        }
      </style>
      <article>
        <section><span>Lorem</span></section>
        <section><span>Lorem</span></section>
      </article>
    `, tt.align, tt.height)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 2)
			section1, section2 := kids[0], kids[1]
			line1 := expectChildren(t, section1, 1)[0]
			line2 := expectChildren(t, section2, 1)[0]
			span1 := expectChildren(t, line1, 1)[0]
			span2 := expectChildren(t, line2, 1)[0]
			wantFloat(t, "section1 x", section1.Base().PositionX, 0)
			wantFloat(t, "span1 x", span1.Base().PositionX, 0)
			wantFloat(t, "section1 y", section1.Base().PositionY, tt.y1)
			wantFloat(t, "span1 y", span1.Base().PositionY, tt.y1)
			wantFloat(t, "section2 x", section2.Base().PositionX, 0)
			wantFloat(t, "span2 x", span2.Base().PositionX, 0)
			wantFloat(t, "section2 y", section2.Base().PositionY, tt.y2)
			wantFloat(t, "span2 y", span2.Base().PositionY, tt.y2)
		})
	}
}

func TestFlexItemPercentage(t *testing.T) {
	// Percentage height on a flex item.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="display: flex; font-size: 15px; line-height: 1">
        <div style="height: 100%">a</div>
      </div>`))
	_, body := pageBody(t, page)
	flex := expectChildren(t, body, 1)[0]
	flexItem := expectChildren(t, flex, 1)[0]
	wantFloat(t, "flex item height", flexItem.Base().Height.V, 15)
}

func TestFlexUndefinedPercentageHeightMultipleLines(t *testing.T) {
	// Undefined percentage height with several flex lines.
	noLogs(t)
	paginate(t, `
      <div style="display: flex; flex-wrap: wrap; height: 100%">
        <div style="width: 100%">a</div>
        <div style="width: 100%">b</div>
      </div>`)
}

func TestFlexAbsolute(t *testing.T) {
	// Absolutely positioned flex container.
	noLogs(t)
	onlyPage(t, paginate(t, `
      <div style="display: flex; position: absolute">
        <div>a</div>
      </div>`))
}

func TestFlexPercentHeight(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <style>
        .a { height: 10px; width: 10px; }
        .b { height: 10%; width: 100%; display: flex; flex-direction: column; }
      </style>
      <div class="a"">
        <div class="b"></div>
      </div>`))
	_, body := pageBody(t, page)
	a := expectChildren(t, body, 1)[0]
	b := expectChildren(t, a, 1)[0]
	wantFloat(t, "a height", a.Base().Height.V, 10)
	wantFloat(t, "b height", b.Base().Height.V, 1)
}

func TestFlexPercentHeightAuto(t *testing.T) {
	// Percentage height inside an auto-height container.
	noLogs(t)
	paginate(t, `
      <style>
        .a { width: 10px; }
        .b { height: 10%; width: 100%; display: flex; flex-direction: column; }
      </style>
      <div class="a"">
        <div class="b"></div>
      </div>`)
}

func TestFlexBreakInsideAvoid(t *testing.T) {
	// Break inside avoid on a flex item.
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 6px 4px }
        html { font-family: testfont; font-size: 2px }
      </style>
      <article style="display: flex; flex-wrap: wrap">
        <div>ABC</div>
        <div style="break-inside: avoid">abc def</div>
      </article>`)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, body := pageBody(t, pages[0])
	article := expectChildren(t, body, 1)[0]
	expectChildren(t, article, 1)
	_, body = pageBody(t, pages[1])
	article = expectChildren(t, body, 1)[0]
	expectChildren(t, article, 1)
}

func TestFlexAbsoluteContent(t *testing.T) {
	// Absolutely positioned child of a flex container.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <section style="display: flex; position: relative">
         <h1 style="position: absolute; top: 0; right: 0">TEST</h1>
         <p>Hello world!</p>
      </section>`))
	_, body := pageBody(t, page)
	section := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, section, 2)
	h1, p := kids[0], kids[1]
	if h1.Base().PositionX == 0 {
		t.Fatalf("h1 x = 0, want non-zero")
	}
	wantFloat(t, "h1 y", h1.Base().PositionY, 0)
	wantFloat(t, "p x", p.Base().PositionX, 0)
	wantFloat(t, "p y", p.Base().PositionY, 0)
}

func TestFlexColumnHeight(t *testing.T) {
	// Flex items in a flex row stretch to the height of the row.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <section style="display: flex; width: 10em">
        <article style="display: flex; flex-direction: column">
          <div>
            Lorem ipsum dolor sit amet
          </div>
        </article>
        <article style="display: flex; flex-direction: column">
          <div>
            Lorem ipsum dolor sit amet
          </div>
        </article>
      </section>
    `))
	_, body := pageBody(t, page)
	section := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, section, 2)
	article1, article2 := kids[0], kids[1]
	wantFloat(t, "article1 height", article1.Base().Height.V, section.Base().Height.V)
	wantFloat(t, "article2 height", article2.Base().Height.V, section.Base().Height.V)
}

func TestFlexColumnHeightMargin(t *testing.T) {
	// Column flex container height is the sum of its items' margin boxes.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <section style="display: flex; flex-direction: column; width: 10em">
        <article style="margin: 5px">
          Lorem ipsum dolor sit amet
        </article>
        <article style="margin: 10px">
          Lorem ipsum dolor sit amet
        </article>
      </section>
    `))
	_, body := pageBody(t, page)
	section := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, section, 2)
	article1, article2 := kids[0], kids[1]
	wantFloat(t, "section height", section.Base().Height.V, article1.Base().MarginHeight()+article2.Base().MarginHeight())
}

func TestFlexColumnWidth(t *testing.T) {
	// Items of a column flex container with a justified child are laid out at the container width.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <main style="display: flex; flex-direction: column;
                   width: 40px; height: 50px; font: 2px testfont">
        <section style="width: 100%; height: 5px">a</section>
        <section style="display: flex; flex: auto; flex-direction: column;
                        justify-content: space-between; width: 100%">
          <div>b</div>
          <div>c</div>
        </section>
      </main>
    `))
	_, body := pageBody(t, page)
	main := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, main, 2)
	section1, section2 := kids[0], kids[1]
	inner := expectChildren(t, section2, 2)
	div1, div2 := inner[0], inner[1]
	wantFloat(t, "section1 width", section1.Base().Width.V, section2.Base().Width.V)
	wantFloat(t, "section2 width", section2.Base().Width.V, main.Base().Width.V)
	wantFloat(t, "div1 width", div1.Base().Width.V, div2.Base().Width.V)
	wantFloat(t, "div1 y", div1.Base().PositionY, 5)
	wantFloat(t, "div2 y", div2.Base().PositionY, 48)
}

func TestFlexColumnInFlexRow(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <body style="display: flex; flex-wrap: wrap; font: 2px testfont">
        <article>1</article>
        <section style="display: flex; flex-direction: column">
          <div>2</div>
        </section>
      </body>
    `))
	_, body := pageBody(t, page)
	kids := expectChildren(t, body, 2)
	article, section := kids[0], kids[1]
	wantFloat(t, "article y", article.Base().PositionY, 0)
	wantFloat(t, "section y", section.Base().PositionY, 0)
	wantFloat(t, "article x", article.Base().PositionX, 0)
	wantFloat(t, "section x", section.Base().PositionX, 2)
}

func TestFlexOverflow(t *testing.T) {
	// Overflowing flex items keep their positions in order.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <style>
        article {
          display: flex;
        }
        section {
          overflow: hidden;
          width: 5px;
        }
      </style>
      <article>
        <section>A</section>
        <section>B</section>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	section1, section2 := kids[0], kids[1]
	wantFloat(t, "section1 x", section1.Base().PositionX, 0)
	wantFloat(t, "section2 x", section2.Base().PositionX, 5)
}

func TestFlexColumnOverflow(t *testing.T) {
	noLogs(t)
	paginate(t, `
      <style>
        @page {size: 20px}
      </style>
      <div style="display: flex; flex-direction: column">
        <div></div>
        <div><div style="height: 40px"></div></div>
        <div><div style="height: 5px"></div></div>
      </div>
    `)
}

func TestInlineFlex(t *testing.T) {
	noLogs(t)
	paginate(t, `
      <style>
        @page {size: 20px}
      </style>
      <div style="display: inline-flex; flex-direction: column">
        <div>test</div>
      </div>
    `)
}

func TestInlineFlexEmptyChild(t *testing.T) {
	noLogs(t)
	paginate(t, `
      <style>
        @page {size: 20px}
      </style>
      <div style="display: inline-flex; flex-direction: column">
        <div></div>
      </div>
    `)
}

func TestInlineFlexAbsoluteBaseline(t *testing.T) {
	noLogs(t)
	paginate(t, `
      <style>
        @page {size: 20px}
      </style>
      <div style="display: inline-flex; flex-direction: column">
        <div style="position: absolute">abs</div>
      </div>
    `)
}

func TestFlexItemOverflow(t *testing.T) {
	// Text in a flex item that is narrower than its content wraps onto more lines.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="display: flex; font: 2px testfont; width: 12px">
        <div>ab</div>
        <div>c d e</div>
        <div>f</div>
      </div>`))
	_, body := pageBody(t, page)
	flex := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, flex, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	wantFloat(t, "div1 width", div1.Base().Width.V, 4)
	wantFloat(t, "div2 width", div2.Base().Width.V, 6)
	wantFloat(t, "div3 width", div3.Base().Width.V, 2)
	lines := expectChildren(t, div2, 2)
	expectText(t, lines[0], "c d")
	expectText(t, lines[1], "e")
}

func TestFlexItemChildBottomMargin(t *testing.T) {
	// A bottom margin on a flex item's child is kept inside the item.
	for _, direction := range []string{"row", "column"} {
		t.Run(direction, func(t *testing.T) {
			noLogs(t)
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <div style="display: flex; font: 2px testfont; flex-direction: %s">
        <section>
          <div style="margin: 2px 0">ab</div>
        </section>
      </div>`, direction)))
			_, body := pageBody(t, page)
			flex := expectChildren(t, body, 1)[0]
			wantFloat(t, "flex content y", flex.Base().ContentBoxY(), 0)
			wantFloat(t, "flex height", flex.Base().Height.V, 6)
			section := expectChildren(t, flex, 1)[0]
			wantFloat(t, "section content y", section.Base().ContentBoxY(), 0)
			wantFloat(t, "section height", section.Base().Height.V, 6)
			div := expectChildren(t, section, 1)[0]
			wantFloat(t, "div content y", div.Base().ContentBoxY(), 2)
			wantFloat(t, "div height", div.Base().Height.V, 2)
		})
	}
}

func TestFlexDirectionRowInlineBlock(t *testing.T) {
	// An inline-block item wraps its text inside the flex item width.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; font: 2px testfont; width: 14px">
        <div style="display: inline-block">A B C D E F</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div width", div.Base().Width.V, 14)
	lines := expectChildren(t, div, 2)
	expectText(t, lines[0], "A B C D")
	expectText(t, lines[1], "E F")
}

func TestFlexFloat(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <div style="float: left">A</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	expectText(t, div, "A")
}

func TestFlexFloatInFlexItem(t *testing.T) {
	// Floats inside flex items are positioned within their item.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; font: 2px testfont">
        <div style="width: 10px"><span style="float: right">abc</span></div>
        <div style="width: 10px"><span style="float: right">abc</span></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	div1, div2 := kids[0], kids[1]
	span1 := expectChildren(t, div1, 1)[0]
	wantFloat(t, "span1 y", span1.Base().PositionY, 0)
	wantFloat(t, "span1 right edge", span1.Base().PositionX+span1.Base().Width.V, 10)
	span2 := expectChildren(t, div2, 1)[0]
	wantFloat(t, "span2 y", span2.Base().PositionY, 0)
	wantFloat(t, "span2 right edge", span2.Base().PositionX+span2.Base().Width.V, 20)
}

func TestFlexDirectionRowDefinedMain(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <div style="width: 10px; padding: 1px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div width", div.Base().Width.V, 10)
	wantFloat(t, "div margin width", div.Base().MarginWidth(), 12)
}

func TestFlexDirectionRowDefinedMainBorderBox(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <div style="box-sizing: border-box; width: 10px; padding: 1px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div width", div.Base().Width.V, 8)
	wantFloat(t, "div margin width", div.Base().MarginWidth(), 10)
}

func TestFlexDirectionColumnDefinedMain(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column">
        <div style="height: 10px; padding: 1px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div height", div.Base().Height.V, 10)
	wantFloat(t, "div margin height", div.Base().MarginHeight(), 12)
}

func TestFlexDirectionColumnDefinedMainBorderBox(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column">
        <div style="box-sizing: border-box; height: 10px; padding: 1px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div height", div.Base().Height.V, 8)
	wantFloat(t, "div margin height", div.Base().MarginHeight(), 10)
}

func TestFlexItemNegativeMargin(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <div style="margin-left: -20px; height: 10px; width: 10px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div height", div.Base().Height.V, 10)
	wantFloat(t, "div width", div.Base().Width.V, 10)
}

func TestFlexItemAutoMarginMain(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; width: 100px">
        <div style="margin-left: auto; height: 10px; width: 10px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div height", div.Base().Height.V, 10)
	wantFloat(t, "div width", div.Base().Width.V, 10)
	wantFloat(t, "div margin left", div.Base().MarginLeft.V, 90)
}

func TestFlexItemAutoMarginCross(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; height: 100px">
        <div style="margin-top: auto; height: 10px; width: 10px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div height", div.Base().Height.V, 10)
	wantFloat(t, "div width", div.Base().Width.V, 10)
	wantFloat(t, "div margin top", div.Base().MarginTop.V, 90)
}

func TestFlexDirectionColumnItemAutoMargin(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="font: 2px testfont; width: 30px; display: flex;
                  flex-direction: column; align-items: flex-start">
          <article style="margin: 0 auto">XXXX</article>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	article := expectChildren(t, div, 1)[0]
	wantFloat(t, "article width", article.Base().Width.V, 8)
	wantFloat(t, "article margin left", article.Base().MarginLeft.V, 11)
}

func TestFlexItemAutoMarginFlexBasis(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <div style="margin-left: auto; height: 10px; flex-basis: 10px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div height", div.Base().Height.V, 10)
	wantFloat(t, "div width", div.Base().Width.V, 10)
}

func TestFlexDirectionRowJustify(t *testing.T) {
	noLogs(t)
	tests := []struct {
		align      string
		x1, x2, x3 float64
	}{
		{"start", 0, 2, 4},
		{"flex-start", 0, 2, 4},
		{"left", 0, 2, 4},
		{"end", 6, 8, 10},
		{"flex-end", 6, 8, 10},
		{"right", 6, 8, 10},
		{"center", 3, 5, 7},
		{"space-between", 0, 5, 10},
		{"space-around", 1, 5, 9},
		{"space-evenly", 1.5, 5, 8.5},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <article style="width: 12px; font: 2px testfont;
                      display: flex; justify-content: %s">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `, tt.align)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 3)
			div1, div2, div3 := kids[0], kids[1], kids[2]
			expectText(t, div1, "A")
			expectText(t, div2, "B")
			expectText(t, div3, "C")
			requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
			wantFloat(t, "article x", article.Base().PositionX, 0)
			wantFloat(t, "div1 x", div1.Base().PositionX, tt.x1)
			wantFloat(t, "div2 x", div2.Base().PositionX, tt.x2)
			wantFloat(t, "div3 x", div3.Base().PositionX, tt.x3)
		})
	}
}

func TestFlexDirectionColumnJustify(t *testing.T) {
	noLogs(t)
	tests := []struct {
		align      string
		y1, y2, y3 float64
	}{
		{"start", 0, 2, 4},
		{"flex-start", 0, 2, 4},
		{"left", 0, 2, 4},
		{"end", 6, 8, 10},
		{"flex-end", 6, 8, 10},
		{"right", 6, 8, 10},
		{"center", 3, 5, 7},
		{"space-between", 0, 5, 10},
		{"space-around", 1, 5, 9},
		{"space-evenly", 1.5, 5, 8.5},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <article style="height: 12px; font: 2px testfont;
                      display: flex; flex-direction: column; justify-content: %s">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `, tt.align)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 3)
			div1, div2, div3 := kids[0], kids[1], kids[2]
			expectText(t, div1, "A")
			expectText(t, div2, "B")
			expectText(t, div3, "C")
			requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
			wantFloat(t, "article y", article.Base().PositionY, 0)
			wantFloat(t, "div1 y", div1.Base().PositionY, tt.y1)
			wantFloat(t, "div2 y", div2.Base().PositionY, tt.y2)
			wantFloat(t, "div3 y", div3.Base().PositionY, tt.y3)
		})
	}
}

func TestFlexDirectionRowJustifyGap(t *testing.T) {
	noLogs(t)
	tests := []struct {
		align      string
		x1, x2, x3 float64
	}{
		{"start", 0, 4, 8},
		{"flex-start", 0, 4, 8},
		{"left", 0, 4, 8},
		{"end", 6, 10, 14},
		{"flex-end", 6, 10, 14},
		{"right", 6, 10, 14},
		{"center", 3, 7, 11},
		{"space-between", 0, 7, 14},
		{"space-around", 1, 7, 13},
		{"space-evenly", 1.5, 7, 12.5},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <article style="width: 16px; font: 2px testfont; gap: 2px;
                      display: flex; justify-content: %s">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `, tt.align)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 3)
			div1, div2, div3 := kids[0], kids[1], kids[2]
			expectText(t, div1, "A")
			expectText(t, div2, "B")
			expectText(t, div3, "C")
			requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
			wantFloat(t, "article x", article.Base().PositionX, 0)
			wantFloat(t, "div1 x", div1.Base().PositionX, tt.x1)
			wantFloat(t, "div2 x", div2.Base().PositionX, tt.x2)
			wantFloat(t, "div3 x", div3.Base().PositionX, tt.x3)
		})
	}
}

func TestFlexDirectionColumnJustifyGap(t *testing.T) {
	noLogs(t)
	tests := []struct {
		align      string
		y1, y2, y3 float64
	}{
		{"start", 0, 4, 8},
		{"flex-start", 0, 4, 8},
		{"left", 0, 4, 8},
		{"end", 6, 10, 14},
		{"flex-end", 6, 10, 14},
		{"right", 6, 10, 14},
		{"center", 3, 7, 11},
		{"space-between", 0, 7, 14},
		{"space-around", 1, 7, 13},
		{"space-evenly", 1.5, 7, 12.5},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <article style="height: 16px; font: 2px testfont; gap: 2px;
                      display: flex; flex-direction: column; justify-content: %s">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `, tt.align)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 3)
			div1, div2, div3 := kids[0], kids[1], kids[2]
			expectText(t, div1, "A")
			expectText(t, div2, "B")
			expectText(t, div3, "C")
			requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
			wantFloat(t, "article y", article.Base().PositionY, 0)
			wantFloat(t, "div1 y", div1.Base().PositionY, tt.y1)
			wantFloat(t, "div2 y", div2.Base().PositionY, tt.y2)
			wantFloat(t, "div3 y", div3.Base().PositionY, tt.y3)
		})
	}
}

func TestFlexDirectionRowJustifyGapWrap(t *testing.T) {
	noLogs(t)
	tests := []struct {
		align      string
		x1, x2, x3 float64
	}{
		{"start", 0, 4, 0},
		{"flex-start", 0, 4, 0},
		{"left", 0, 4, 0},
		{"end", 3, 7, 7},
		{"flex-end", 3, 7, 7},
		{"right", 3, 7, 7},
		{"center", 1.5, 5.5, 3.5},
		{"space-between", 0, 7, 0},
		{"space-around", 0.75, 6.25, 3.5},
		{"space-evenly", 1, 6, 3.5},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <article style="width: 9px; font: 2px testfont; gap: 1px 2px;
                      display: flex; flex-wrap: wrap; justify-content: %s">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `, tt.align)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 3)
			div1, div2, div3 := kids[0], kids[1], kids[2]
			expectText(t, div1, "A")
			expectText(t, div2, "B")
			expectText(t, div3, "C")
			requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, article.Base().PositionY, 0)
			wantFloat(t, "div3 y", div3.Base().PositionY, 3)
			wantFloat(t, "article x", article.Base().PositionX, 0)
			wantFloat(t, "div1 x", div1.Base().PositionX, tt.x1)
			wantFloat(t, "div2 x", div2.Base().PositionX, tt.x2)
			wantFloat(t, "div3 x", div3.Base().PositionX, tt.x3)
		})
	}
}

func TestFlexDirectionColumnJustifyGapWrap(t *testing.T) {
	noLogs(t)
	tests := []struct {
		align      string
		y1, y2, y3 float64
	}{
		{"start", 0, 4, 0},
		{"flex-start", 0, 4, 0},
		{"left", 0, 4, 0},
		{"end", 3, 7, 7},
		{"flex-end", 3, 7, 7},
		{"right", 3, 7, 7},
		{"center", 1.5, 5.5, 3.5},
		{"space-between", 0, 7, 0},
		{"space-around", 0.75, 6.25, 3.5},
		{"space-evenly", 1, 6, 3.5},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <article style="height: 9px; width: 9px; font: 2px testfont; gap: 2px 1px;
                      display: flex; flex-wrap: wrap; flex-direction: column;
                      justify-content: %s">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `, tt.align)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 3)
			div1, div2, div3 := kids[0], kids[1], kids[2]
			expectText(t, div1, "A")
			expectText(t, div2, "B")
			expectText(t, div3, "C")
			requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, article.Base().PositionX, 0)
			wantFloat(t, "div3 x", div3.Base().PositionX, 5)
			wantFloat(t, "article y", article.Base().PositionY, 0)
			wantFloat(t, "div1 y", div1.Base().PositionY, tt.y1)
			wantFloat(t, "div2 y", div2.Base().PositionY, tt.y2)
			wantFloat(t, "div3 y", div3.Base().PositionY, tt.y3)
		})
	}
}

func TestFlexDirectionRowStretchNoGrow(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="font: 2px testfont; width: 10px;
                      display: flex; justify-content: stretch">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	requireEqual(t, "width", div1.Base().Width.V, div2.Base().Width.V, div3.Base().Width.V, 2)
	wantFloat(t, "article x", article.Base().PositionX, 0)
	wantFloat(t, "div1 x", div1.Base().PositionX, 0)
	wantFloat(t, "div2 x", div2.Base().PositionX, 2)
	wantFloat(t, "div3 x", div3.Base().PositionX, 4)
}

func TestFlexDirectionRowStretchGrow(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="font: 2px testfont; width: 10px;
                      display: flex; justify-content: stretch">
        <div>A</div>
        <div style="flex-grow: 3">B</div>
        <div style="flex-grow: 1">C</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 3)
	div1, div2, div3 := kids[0], kids[1], kids[2]
	expectText(t, div1, "A")
	expectText(t, div2, "B")
	expectText(t, div3, "C")
	requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
	wantFloat(t, "div1 width", div1.Base().Width.V, 2)
	wantFloat(t, "div2 width", div2.Base().Width.V, 5)
	wantFloat(t, "div3 width", div3.Base().Width.V, 3)
	wantFloat(t, "article x", article.Base().PositionX, 0)
	wantFloat(t, "div1 x", div1.Base().PositionX, 0)
	wantFloat(t, "div2 x", div2.Base().PositionX, 2)
	wantFloat(t, "div3 x", div3.Base().PositionX, 7)
}

func TestFlexDirectionRowJustifyMarginPadding(t *testing.T) {
	noLogs(t)
	tests := []struct {
		align      string
		x1, x2, x3 float64
	}{
		{"start", 0, 6, 12},
		{"flex-start", 0, 6, 12},
		{"left", 0, 6, 12},
		{"end", 6, 12, 18},
		{"flex-end", 6, 12, 18},
		{"right", 6, 12, 18},
		{"center", 3, 9, 15},
		{"space-between", 0, 9, 18},
		{"space-around", 1, 9, 17},
		{"space-evenly", 1.5, 9, 16.5},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <article style="width: 20px; font: 2px testfont;
                      display: flex; justify-content: %s">
        <div style="margin: 0 1em">A</div>
        <div style="padding: 0 1em">B</div>
        <div>C</div>
      </article>
    `, tt.align)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 3)
			div1, div2, div3 := kids[0], kids[1], kids[2]
			expectText(t, div1, "A")
			expectText(t, div2, "B")
			expectText(t, div3, "C")
			requireEqual(t, "y", div1.Base().PositionY, div2.Base().PositionY, div3.Base().PositionY, article.Base().PositionY)
			wantFloat(t, "article x", article.Base().PositionX, 0)
			wantFloat(t, "article width", article.Base().Width.V, 20)
			wantFloat(t, "div1 x", div1.Base().PositionX, tt.x1)
			wantFloat(t, "div2 x", div2.Base().PositionX, tt.x2)
			wantFloat(t, "div3 x", div3.Base().PositionX, tt.x3)
			wantFloat(t, "div1 margin width", div1.Base().MarginWidth(), 6)
			wantFloat(t, "div2 margin width", div2.Base().MarginWidth(), 6)
			wantFloat(t, "div3 margin width", div3.Base().MarginWidth(), 2)
		})
	}
}

func TestFlexDirectionColumnJustifyMarginPadding(t *testing.T) {
	noLogs(t)
	tests := []struct {
		align      string
		y1, y2, y3 float64
	}{
		{"start", 0, 6, 12},
		{"flex-start", 0, 6, 12},
		{"left", 0, 6, 12},
		{"end", 6, 12, 18},
		{"flex-end", 6, 12, 18},
		{"right", 6, 12, 18},
		{"center", 3, 9, 15},
		{"space-between", 0, 9, 18},
		{"space-around", 1, 9, 17},
		{"space-evenly", 1.5, 9, 16.5},
	}
	for _, tt := range tests {
		t.Run(tt.align, func(t *testing.T) {
			page := onlyPage(t, paginate(t, fmt.Sprintf(`
      <article style="height: 20px; font: 2px testfont;
                      display: flex; flex-direction: column; justify-content: %s">
        <div style="margin: 1em 0">A</div>
        <div style="padding: 1em 0">B</div>
        <div>C</div>
      </article>
    `, tt.align)))
			_, body := pageBody(t, page)
			article := expectChildren(t, body, 1)[0]
			kids := expectChildren(t, article, 3)
			div1, div2, div3 := kids[0], kids[1], kids[2]
			expectText(t, div1, "A")
			expectText(t, div2, "B")
			expectText(t, div3, "C")
			requireEqual(t, "x", div1.Base().PositionX, div2.Base().PositionX, div3.Base().PositionX, article.Base().PositionX)
			wantFloat(t, "article y", article.Base().PositionY, 0)
			wantFloat(t, "article height", article.Base().Height.V, 20)
			wantFloat(t, "div1 y", div1.Base().PositionY, tt.y1)
			wantFloat(t, "div2 y", div2.Base().PositionY, tt.y2)
			wantFloat(t, "div3 y", div3.Base().PositionY, tt.y3)
			wantFloat(t, "div1 margin height", div1.Base().MarginHeight(), 6)
			wantFloat(t, "div2 margin height", div2.Base().MarginHeight(), 6)
			wantFloat(t, "div3 margin height", div3.Base().MarginHeight(), 2)
		})
	}
}

func TestFlexItemTable(t *testing.T) {
	// Table layout inside flex items.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; font: 2px testfont">
        <table><tr><td>A</tr></td></table>
        <table><tr><td>B</tr></td></table>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	wrapper1, wrapper2 := kids[0], kids[1]
	wantFloat(t, "wrapper1 width", wrapper1.Base().Width.V, 2)
	wantFloat(t, "wrapper2 width", wrapper2.Base().Width.V, 2)
	wantFloat(t, "wrapper1 x", wrapper1.Base().PositionX, 0)
	wantFloat(t, "wrapper2 x", wrapper2.Base().PositionX, 2)
}

func TestFlexItemTableWidth(t *testing.T) {
	// Table layout with percentage width inside flex items.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; font: 2px testfont; width: 40px">
        <table style="width: 25%"><tr><td>A</tr></td></table>
        <table style="width: 25%"><tr><td>B</tr></td></table>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	wrapper1, wrapper2 := kids[0], kids[1]
	wantFloat(t, "wrapper1 width", wrapper1.Base().Width.V, 10)
	wantFloat(t, "wrapper2 width", wrapper2.Base().Width.V, 10)
	wantFloat(t, "wrapper1 x", wrapper1.Base().PositionX, 0)
	wantFloat(t, "wrapper2 x", wrapper2.Base().PositionX, 10)
}

func TestFlexWidthOnParent(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="font: 2px testfont; width: 30px; display: flex;
                  flex-direction: column; align-items: flex-start">
          <article>XXXX</article>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	article := expectChildren(t, div, 1)[0]
	wantFloat(t, "article width", article.Base().Width.V, 8)
}

func TestFlexColumnItemFlex1(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="font: 2px testfont; display: flex; flex-direction: column">
          <article>XXXX</article>
          <article style="flex: 1">XXXX</article>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	wantFloat(t, "div height", div.Base().Height.V, 4)
}

func TestFlexRowItemFlex0(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="font: 2px testfont; display: flex">
          <article style="flex: 0">XXXX</article>
          <article style="flex: 0">XXXX</article>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, div, 2)
	article1, article2 := kids[0], kids[1]
	wantFloat(t, "article1 x", article1.Base().PositionX, 0)
	wantFloat(t, "article1 width", article1.Base().Width.V, 8)
	wantFloat(t, "article2 x", article2.Base().PositionX, 8)
	wantFloat(t, "article2 width", article2.Base().Width.V, 8)
}

func TestFlexItemIntrinsicWidth(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="width: 100px; height: 100px;
                  display: flex; flex-direction: column; align-items: center">
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100">
          <rect width="200" height="100" fill="red" />
        </svg>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	svg := expectChildren(t, div, 1)[0]
	wantFloat(t, "svg width", svg.Base().Width.V, 100)
}

func TestFlexAlignContentNegative(t *testing.T) {
	// Negative free space in align-content: center puts lines above the container.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="height: 6px; width: 20px;
                  display: flex; flex-wrap: wrap; align-content: center">
        <span style="height: 2px; flex: none; margin: 1px; width: 8px"></span>
        <span style="height: 2px; flex: none; margin: 1px; width: 8px"></span>
        <span style="height: 2px; flex: none; margin: 1px; width: 8px"></span>
        <span style="height: 2px; flex: none; margin: 1px; width: 8px"></span>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, div, 4)
	span1, span2, span3, span4 := kids[0], kids[1], kids[2], kids[3]
	requireEqual(t, "height", span1.Base().Height.V, span2.Base().Height.V, span3.Base().Height.V, span4.Base().Height.V, 2)
	requireEqual(t, "width", span1.Base().Width.V, span2.Base().Width.V, span3.Base().Width.V, span4.Base().Width.V, 8)
	requireEqual(t, "x of first column", span1.Base().PositionX, span3.Base().PositionX, 0)
	requireEqual(t, "x of second column", span2.Base().PositionX, span4.Base().PositionX, 10)
	requireEqual(t, "y of first row", span1.Base().PositionY, span2.Base().PositionY, -1)
	requireEqual(t, "y of second row", span3.Base().PositionY, span4.Base().PositionY, 3)
}

func TestFlexShrink(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; width: 300px">
        <div style="flex: 0 2 auto; width: 300px"></div>
        <div style="width: 200px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	div1, div2 := kids[0], kids[1]
	requireEqual(t, "width", div1.Base().Width.V, div2.Base().Width.V, 150)
}

func TestFlexItemIntrinsicWidthShrink(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="width: 10px; height: 100px; display: flex; flex-direction: column">
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="100">
          <rect width="100" height="100" fill="red" />
        </svg>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	svg := expectChildren(t, div, 1)[0]
	wantFloat(t, "svg width", svg.Base().Width.V, 100)
}

func TestFlexItemIntrinsicHeightShrink(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="width: 100px; height: 10px; display: flex; line-height: 0">
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" height="100">
          <rect width="100" height="100" fill="red" />
        </svg>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	svg := expectChildren(t, div, 1)[0]
	wantFloat(t, "svg height", svg.Base().Height.V, 100)
}

func TestFlexWrapInFlex(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <main style="display: flex; font: 2px testfont">
        <div style="display: flex; flex-wrap: wrap">
          <section style="width: 25%">A</section>
          <section style="flex: 1 75%">B</section>
        </div>
      </main>
    `))
	_, body := pageBody(t, page)
	main := expectChildren(t, body, 1)[0]
	div := expectChildren(t, main, 1)[0]
	kids := expectChildren(t, div, 2)
	section1, section2 := kids[0], kids[1]
	requireEqual(t, "y", section1.Base().PositionY, section2.Base().PositionY, 0)
	wantFloat(t, "section1 x", section1.Base().PositionX, 0)
	wantFloat(t, "section2 x", section2.Base().PositionX, 1)
}

func TestFlexAutoBreakBefore(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 4px 5px }
        body { font: 2px testfont }
      </style>
      <p>A<br>B</p>
      <article style="display: flex">
        <div>A</div>
      </article>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, body := pageBody(t, pages[0])
	p := expectChildren(t, body, 1)[0]
	wantFloat(t, "p height", p.Base().Height.V, 4)
	_, body = pageBody(t, pages[1])
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article height", article.Base().Height.V, 2)
}

func TestFlexGrowInFlexColumn(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <html style="width: 14px">
        <body style="display: flex; flex-direction: column;
                     border: 1px solid; padding: 1px">
          <main style="flex: 1 1 auto; min-height: 0">
            <div style="height: 5px">
    `))
	_, body := pageBody(t, page)
	main := expectChildren(t, body, 1)[0]
	div := expectChildren(t, main, 1)[0]
	requireEqual(t, "height", body.Base().Height.V, div.Base().Height.V, 5)
	requireEqual(t, "width", body.Base().Width.V, div.Base().Width.V, 10)
	wantFloat(t, "body margin width", body.Base().MarginWidth(), 14)
	wantFloat(t, "body margin height", body.Base().MarginHeight(), 9)
}

func TestFlexCollapsingMargin(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <p style="margin-bottom: 20px; height: 100px">ABC</p>
      <article style="display: flex; margin-top: 10px">
        <div>A</div>
      </article>
    `))
	_, body := pageBody(t, page)
	kids := expectChildren(t, body, 2)
	p, article := kids[0], kids[1]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "p y", p.Base().PositionY, 0)
	wantFloat(t, "p height", p.Base().Height.V, 100)
	wantFloat(t, "article y", article.Base().PositionY, 110)
	wantFloat(t, "div y", div.Base().PositionY, 120)
}

func TestFlexDirectionColumnNextPage(t *testing.T) {
	// A column flex container that continues on the next page keeps its items in order.
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 4px 5px }
        html { font: 2px/1 testfont }
      </style>
      <div>1</div>
      <article style="display: flex; flex-direction: column">
        <div>A</div>
        <div>B</div>
        <div>C</div>
      </article>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, body := pageBody(t, pages[0])
	kids := expectChildren(t, body, 2)
	div, article := kids[0], kids[1]
	expectText(t, div, "1")
	wantFloat(t, "text 1 y", firstTextBox(t, div).Base().PositionY, 0)
	itemA := childAt(t, article, 0)
	expectText(t, itemA, "A")
	wantFloat(t, "text A y", firstTextBox(t, itemA).Base().PositionY, 2)
	_, body = pageBody(t, pages[1])
	article = expectChildren(t, body, 1)[0]
	itemB := childAt(t, article, 0)
	expectText(t, itemB, "B")
	wantFloat(t, "text B y", firstTextBox(t, itemB).Base().PositionY, 0)
	itemC := childAt(t, article, 1)
	expectText(t, itemC, "C")
	wantFloat(t, "text C y", firstTextBox(t, itemC).Base().PositionY, 2)
}

func TestFlex1ItemPadding(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; width: 100px; font: 2px testfont">
        <div>abc</div>
        <div style="flex: 1; padding-right: 5em">def</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	div1, div2 := kids[0], kids[1]
	wantFloat(t, "border widths sum", div1.Base().BorderWidth()+div2.Base().BorderWidth(), article.Base().Width.V)
}

func TestFlex1ItemPaddingDirectionColumn(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; flex-direction: column; height: 100px;
                      font: 2px testfont">
        <div>abc</div>
        <div style="flex: 1; padding-top: 5em">def</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	div1, div2 := kids[0], kids[1]
	wantFloat(t, "border heights sum", div1.Base().BorderHeight()+div2.Base().BorderHeight(), article.Base().Height.V)
}

func TestFlexItemReplaced(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <div style="display: flex">
        <svg style="display: block" height="100" width="100" xmlns="http://www.w3.org/2000/svg">
          <circle r="45" cx="50" cy="50" fill="red" />
        </svg>
      </div>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	svg := expectChildren(t, div, 1)[0]
	requireEqual(t, "svg size", svg.Base().Width.V, svg.Base().Height.V, 100)
}

func TestFlexNestedColumn(t *testing.T) {
	// A column flex item nested in a column flex container takes the full width.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <section style="display: flex; flex-direction: column; width: 200px">
        <div style="display: flex; flex-direction: column">
          <p>
            A
          </p>
        </div>
      </section>
    `))
	_, body := pageBody(t, page)
	section := expectChildren(t, body, 1)[0]
	div := expectChildren(t, section, 1)[0]
	p := expectChildren(t, div, 1)[0]
	wantFloat(t, "p width", p.Base().Width.V, 200)
}

func TestFlexBlockifyImage(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; line-height: 2">
        <img src="pattern.png">
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	img := expectChildren(t, article, 1)[0]
	requireEqual(t, "height", article.Base().Height.V, img.Base().Height.V, 4)
}

func TestFlexImageMaxWidth(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <img src="pattern.png" style="max-width: 2px">
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	img := expectChildren(t, article, 1)[0]
	requireEqual(t, "size", article.Base().Height.V, img.Base().Height.V, img.Base().Width.V, 2)
}

func TestFlexImageMaxHeight(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex">
        <img src="pattern.png" style="max-height: 2px">
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	img := expectChildren(t, article, 1)[0]
	requireEqual(t, "size", article.Base().Height.V, img.Base().Height.V, img.Base().Width.V, 2)
}

func TestFlexImageMinWidth(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; width: 20px">
        <img style="min-width: 10px; flex: 1 0 auto" src="pattern.png">
        <div style="flex: 1 0 1px"></div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, article, 2)
	img, div := kids[0], kids[1]
	requireEqual(t, "size", article.Base().Height.V, img.Base().Height.V, img.Base().Width.V, div.Base().Height.V, 10)
}

func TestFlexImageJustifyContent(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="width: 100px; display: flex; justify-content: end">
        <img src="pattern.png">
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	img := expectChildren(t, article, 1)[0]
	requireEqual(t, "size", article.Base().Height.V, img.Base().Height.V, img.Base().Width.V, 4)
	wantFloat(t, "article width", article.Base().Width.V, 100)
	wantFloat(t, "img x", img.Base().PositionX, 96)
}

func TestFlexRootFormattingContext(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <html style="display: flex">
        <div>A</div>
      </html>
    `))
	_, body := pageBody(t, page)
	div := expectChildren(t, body, 1)[0]
	expectText(t, div, "A")
	wantFloat(t, "div y", div.Base().PositionY, body.Base().PositionY)
	wantFloat(t, "div x", div.Base().PositionX, body.Base().PositionX)
}

func TestFlexHeightPageOverflow(t *testing.T) {
	// Overflowing flex content does not lose lines when the page ends.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <style>
        @page { size: 4px 6px }
      </style>
      <section style="display: flex; font: 2px testfont; height: 2px">
        <div style="width: 100%; display: flex; align-content: flex-start">a b c d</div>
      </section>
    `))
	_, body := pageBody(t, page)
	section := expectChildren(t, body, 1)[0]
	div := expectChildren(t, section, 1)[0]
	anonymous := childAt(t, div, 0)
	expectChildren(t, anonymous, 3)
}

func TestFlexBreakAfterPage(t *testing.T) {
	// A break after a flex item moves the following items to the next page.
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 5px }
        body {
          display: flex; flex-direction: column;
          font: 2px/1 testfont; margin-top: 1px;
        }
      </style>
      <div style="height: 10px">a</div>
      <section>
        <div style="break-after: page">b</div>
        <div>c</div>
      </section>
    `)
	if len(pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(pages))
	}
	_, body := pageBody(t, pages[0])
	div := expectChildren(t, body, 1)[0]
	wantFloat(t, "div y", div.Base().PositionY, 1)
	wantFloat(t, "div height", div.Base().Height.V, 10)
	expectText(t, div, "a")

	_, body = pageBody(t, pages[1])
	wantFloat(t, "body y", body.Base().PositionY, 0)
	wantFloat(t, "body height", body.Base().Height.V, 5)
	section := expectChildren(t, body, 1)[0]
	div = expectChildren(t, section, 1)[0]
	wantFloat(t, "div y", div.Base().PositionY, 0)
	wantFloat(t, "div height", div.Base().Height.V, 2)
	expectText(t, div, "b")

	_, body = pageBody(t, pages[2])
	wantFloat(t, "body y", body.Base().PositionY, 0)
	wantFloat(t, "body height", body.Base().Height.V, 2)
	section = expectChildren(t, body, 1)[0]
	div = expectChildren(t, section, 1)[0]
	wantFloat(t, "div y", div.Base().PositionY, 0)
	wantFloat(t, "div height", div.Base().Height.V, 2)
	expectText(t, div, "c")
}

func TestFlexBreakFloat(t *testing.T) {
	// Floats inside a flex item that spans a page break.
	noLogs(t)
	paginate(t, `
      <style>
        @page { size: 3px }
        body { font: 2px/1 testfont }
      </style>
      <div></div>
      <div style="display: flex">
        <div style="overflow: hidden">
          <div style="float: left">
            <p>b
            <p>c
    `)
}

func TestFlexInlineTable(t *testing.T) {
	// Inline table inside a flex container.
	noLogs(t)
	paginate(t, `
      <style>
        @page { size: 10px }
        body { font: 2px/1 testfont; display: flex }
        div { display: inline-table }
      </style>
      <div><span>a</span></div>
    `)
}

func TestFlexInlineFlex(t *testing.T) {
	// Inline flex container inside a flex container.
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <style>
        @page { size: 10px }
        body { font: 2px/1 testfont }
        article { display: flex }
        div { display: inline-flex; padding: 1px; border: 1px solid }
      </style>
      <article><div><span>a</span></div></article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div x", div.Base().PositionX, 0)
	wantFloat(t, "div y", div.Base().PositionY, 0)
	wantFloat(t, "div width", div.Base().Width.V, 2)
	span := expectChildren(t, div, 1)[0]
	wantFloat(t, "span x", span.Base().PositionX, 2)
	wantFloat(t, "span y", span.Base().PositionY, 2)
}

func TestFlexInlineGrid(t *testing.T) {
	// Inline grid container inside a flex container.
	page := onlyPage(t, paginate(t, `
      <style>
        @page { size: 10px }
        body { font: 2px/1 testfont }
        article { display: flex }
        div { display: inline-grid; padding: 1px; border: 1px solid }
      </style>
      <article><div><span>a</span></div></article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	div := expectChildren(t, article, 1)[0]
	wantFloat(t, "div x", div.Base().PositionX, 0)
	wantFloat(t, "div y", div.Base().PositionY, 0)
	wantFloat(t, "div width", div.Base().Width.V, 2)
	span := expectChildren(t, div, 1)[0]
	wantFloat(t, "span x", span.Base().PositionX, 2)
	wantFloat(t, "span y", span.Base().PositionY, 2)
}

func TestFlexFloatGap(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `
      <article style="display: flex; float: left; font: 2px/1 testfont; gap: 1px">
        <div>a b</div>
        <div>c d</div>
      </article>
    `))
	_, body := pageBody(t, page)
	article := expectChildren(t, body, 1)[0]
	wantFloat(t, "article width", article.Base().Width.V, 13)
	kids := expectChildren(t, article, 2)
	div1, div2 := kids[0], kids[1]
	requireEqual(t, "width", div1.Base().Width.V, div2.Base().Width.V, 6)
	wantFloat(t, "div1 x", div1.Base().PositionX, 0)
	wantFloat(t, "div2 x", div2.Base().PositionX, 7)
}
