package layout

import "testing"

// A grid item is the root of its own formatting context: its floats are laid
// out inside its area and never reach the grid container. A float that is
// taller than the content of an item with an auto height sticks out of the
// item without making the item, its row or the container taller.
func TestGridItemFloatSticksOutOfAutoHeightItem(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article { display: grid; grid-template-columns: 6px 6px; font: 2px / 1 testfont }
        i { float: left; width: 2px; height: 10px }
      </style>
      <article>
        <div><i></i>a</div>
        <div>b</div>
      </article>
    `)
	kids := expectChildren(t, article, 2)
	wantFloat(t, "article height", boxHeight(article), 2)
	wantFloat(t, "first item height", boxHeight(kids[0]), 2)
	wantFloat(t, "second item x", posX(kids[1]), 6)
	wantFloat(t, "second item y", posY(kids[1]), 0)
	float := expectChildren(t, kids[0], 2)[0]
	wantFloat(t, "float x", posX(float), 0)
	wantFloat(t, "float y", posY(float), 0)
	wantFloat(t, "float height", boxHeight(float), 10)
}

// The float of an item does not move the text of the next row, which has its
// own formatting context.
func TestGridItemFloatDoesNotPushTheNextRow(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article { display: grid; grid-template-columns: 6px; font: 2px / 1 testfont }
        i { float: right; width: 2px; height: 10px }
      </style>
      <article>
        <div><i></i>a</div>
        <div>b</div>
      </article>
    `)
	kids := expectChildren(t, article, 2)
	wantFloat(t, "first item height", boxHeight(kids[0]), 2)
	wantFloat(t, "second item y", posY(kids[1]), 2)
	float := expectChildren(t, kids[0], 2)[0]
	wantFloat(t, "float x", posX(float), 4)
	line := expectChildren(t, kids[1], 1)[0]
	wantFloat(t, "second row line x", posX(line), 0)
}
