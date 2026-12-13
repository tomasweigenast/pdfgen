package layout

import "testing"

// An auto-fit repeat collapses the repeated tracks that hold no item to
// zero, with the gaps on either side of them (CSS Grid 1 §7.2.3.2).
func TestGridAutoFitCollapsesEmptyTracks(t *testing.T) {
	noLogs(t)
	// 5 columns fit; 3 of them are empty and collapse, so the 2 left are
	// centered in the 500px.
	_, items := autoFillGrid(t, "width:500px;justify-content:center;grid-template-columns:repeat(auto-fit,100px)", 2)
	wantXs(t, items, 150, 250)
}

func TestGridAutoFillKeepsEmptyTracks(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "width:500px;justify-content:center;grid-template-columns:repeat(auto-fill,100px)", 2)
	wantXs(t, items, 0, 100)
}

func TestGridAutoFitFlexibleTracksShareTheCollapsedSpace(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "width:500px;grid-template-columns:repeat(auto-fit,minmax(100px,1fr))", 2)
	wantXs(t, items, 0, 250)
	wantFloat(t, "item width", boxWidth(items[0]), 250)
}

func TestGridAutoFitCollapsesTheGaps(t *testing.T) {
	noLogs(t)
	// 3 repetitions fit in 330px with 10px gaps; the 2 empty ones collapse
	// with both of their gaps, so the item ends at the right edge.
	_, items := autoFillGrid(t, "width:330px;column-gap:10px;justify-content:end;grid-template-columns:repeat(auto-fit,100px)", 1)
	wantXs(t, items, 230)
}

func TestGridAutoFitKeepsTracksOfPlacedItems(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `<style>@page{size:500px 2000px} body{margin:0;font:10px/1 testfont}
      article>div{height:10px}</style>
      <article style="display:grid;width:400px;grid-template-columns:repeat(auto-fit,100px)">
        <div></div><div style="grid-column:3"></div></article>`)
	items := expectChildren(t, article, 2)
	// The second column is empty and collapses; the fourth too.
	wantXs(t, items, 0, 100)
}

func TestGridAutoFitBetweenFixedTracks(t *testing.T) {
	noLogs(t)
	// 50px and 30px leave 270px for 2 repetitions; with 2 items the second
	// repetition is empty and collapses, and the last track follows the
	// first repetition.
	_, article := gridPage(t, `<style>@page{size:500px 2000px} body{margin:0;font:10px/1 testfont}
      article>div{height:10px}</style>
      <article style="display:grid;width:350px;grid-template-columns:50px repeat(auto-fit,100px) 30px">
        <div></div><div></div><div style="grid-column:4"></div></article>`)
	items := expectChildren(t, article, 3)
	wantXs(t, items, 0, 50, 150)
}

func TestGridAutoFitRows(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "height:100px;align-content:end;grid-auto-flow:column;grid-template-rows:repeat(auto-fit,20px)", 2)
	// 5 rows fit; 3 collapse and the 2 left sit at the bottom.
	wantFloat(t, "item 1 y", posY(items[0]), 60)
	wantFloat(t, "item 2 y", posY(items[1]), 80)
}

func TestGridAutoFitWithoutItemsCollapsesEveryTrack(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `<style>@page{size:500px 2000px} body{margin:0}</style>
      <article style="display:grid;width:300px;grid-template-rows:repeat(auto-fit,100px);height:auto"></article>`)
	wantFloat(t, "article height", boxHeight(article), 0)
}

// Out-of-flow children are not grid items: they keep no auto-fit track.
func TestGridAutoFitIgnoresOutOfFlowChildren(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `<style>@page{size:500px 2000px} body{margin:0;font:10px/1 testfont}
      article>div{height:10px}</style>
      <article style="display:grid;width:200px;justify-content:center;grid-template-columns:repeat(auto-fit,100px)">
        <div></div><div style="position:absolute"></div></article>`)
	items := expectChildren(t, article, 2)
	wantFloat(t, "in-flow item x", posX(items[0]), 50)
}

// When every row collapses, the gaps go with them and the grid is empty.
func TestGridAutoFitCollapsedRowsLeaveNoGap(t *testing.T) {
	noLogs(t)
	page := onlyPage(t, paginate(t, `<style>@page{size:500px 2000px} body{margin:0;font:10px/1 testfont}</style>
      <article style="display:grid;width:300px;row-gap:10px;grid-template-rows:repeat(auto-fit,100px)"></article>
      <div>after</div>`))
	_, body := pageBody(t, page)
	children := expectChildren(t, body, 2)
	wantFloat(t, "article height", boxHeight(children[0]), 0)
	wantFloat(t, "next sibling y", posY(children[1]), 0)
}
