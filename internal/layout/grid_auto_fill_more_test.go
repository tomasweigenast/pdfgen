package layout

import (
	"testing"
)

// A fixed maximum counts as the size of a track of an auto repeat (CSS Grid 1
// §7.2.3.2): two 200px tracks do not fit in 350px.
func TestGridAutoFillMinmaxUsesDefiniteMaximum(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "width:350px;grid-template-columns:repeat(auto-fill,minmax(100px,200px))", 3)
	wantXs(t, items, 0, 0, 0)
	wantFloat(t, "second item y", posY(items[1]), 10)
}

// A keyword minimum leaves the fixed maximum as the size of the track.
func TestGridAutoFillMinmaxKeywordBreadths(t *testing.T) {
	noLogs(t)
	for _, track := range []string{"minmax(auto,100px)", "minmax(min-content,100px)", "minmax(max-content,100px)"} {
		_, items := autoFillGrid(t, "width:350px;grid-template-columns:repeat(auto-fill,"+track+")", 4)
		wantXs(t, items, 0, 100, 200, 0)
	}
}

// A percentage track resolves against the content box of the container.
func TestGridAutoFillPercentageTrack(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "width:300px;grid-template-columns:repeat(auto-fill,50%)", 3)
	wantXs(t, items, 0, 150, 0)
	wantFloat(t, "third item y", posY(items[2]), 10)
}

// Each repetition adds all of its tracks and the gaps before them.
func TestGridAutoFillMultipleTracksPerRepetition(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "width:450px;grid-template-columns:repeat(auto-fill,100px 100px)", 5)
	wantXs(t, items, 0, 100, 200, 300, 0)

	noLogs(t)
	_, items = autoFillGrid(t, "width:450px;column-gap:10px;grid-template-columns:repeat(auto-fill,100px 100px)", 5)
	wantXs(t, items, 0, 110, 220, 330, 0)
}

// The repetition counts the gap between itself and a fixed track on either
// side (CSS Grid 1 §7.2.3.2).
func TestGridAutoFillBetweenFixedTracksWithGap(t *testing.T) {
	noLogs(t)
	// 410px hold 50 + 10 + 100 + 10 + 100 + 10 + 50; a third 100px does not.
	_, items := autoFillGrid(t, "width:410px;column-gap:10px;grid-template-columns:50px repeat(auto-fill,100px) 50px", 5)
	wantXs(t, items, 0, 60, 170, 280, 0)
}

// A block-level container with an auto width uses its clamped width as the
// definite size.
func TestGridAutoFillUsesMaxWidth(t *testing.T) {
	noLogs(t)
	article, items := autoFillGrid(t, "max-width:350px;grid-template-columns:repeat(auto-fill,100px)", 4)
	wantFloat(t, "article width", boxWidth(article), 350)
	wantXs(t, items, 0, 100, 200, 0)
}

// With only a minimum height, the repetitions are the fewest that reach it.
func TestGridAutoFillRowsUseMinHeight(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "min-height:50px;grid-auto-flow:column;grid-template-rows:repeat(auto-fill,20px)", 4)
	wantFloat(t, "third item y", posY(items[2]), 40)
	wantFloat(t, "fourth item y", posY(items[3]), 0)
	if posX(items[3]) <= posX(items[0]) {
		t.Errorf("fourth item x = %v, want a second column", posX(items[3]))
	}
}

// A row auto repeat with a fixed minimum and a flexible maximum counts its
// repetitions and gaps like a fixed one.
func TestGridAutoFillRowsMinmaxWithGap(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "height:85px;row-gap:5px;grid-auto-flow:column;grid-template-rows:repeat(auto-fill,minmax(20px,1fr))", 4)
	// Three 25px rows fill 85px with two 5px gaps.
	wantFloat(t, "third item y", posY(items[2]), 60)
	wantFloat(t, "fourth item y", posY(items[3]), 0)
}

// itemXIn lays out one item with the given styles and placement and returns
// its x position.
func itemXIn(t *testing.T, style, placement string) float64 {
	t.Helper()
	_, article := gridPage(t, `<style>@page{size:500px 500px} body{margin:0;font:10px/1 testfont}</style>
      <article style="display:grid;`+style+`">
      <div style="height:10px;`+placement+`"></div></article>`)
	return posX(expectChildren(t, article, 1)[0])
}

// Named lines inside the auto repeat are repeated with the tracks, so the
// geometry matches the equivalent fixed repeat() (CSS Grid 1 §7.2.3.1).
func TestGridAutoFillNamedLinesMatchFixedRepeatWithGap(t *testing.T) {
	noLogs(t)
	for _, placement := range []string{
		"grid-column:a",
		"grid-column:a 2",
		"grid-column:b",
		"grid-column:a / b",
		"grid-column:b 2 / b 3",
		"grid-column:2 / 4",
		"grid-column:-2 / -1",
		"grid-column:5",
	} {
		want := itemXIn(t, "width:440px;column-gap:10px;grid-template-columns:repeat(4,[a] 100px [b])", placement)
		got := itemXIn(t, "width:440px;column-gap:10px;grid-template-columns:repeat(auto-fill,[a] 100px [b])", placement)
		if got != want {
			t.Errorf("%s: x = %v, want %v", placement, got, want)
		}
	}
}
