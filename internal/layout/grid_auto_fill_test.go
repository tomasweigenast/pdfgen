package layout

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// autoFillGrid lays out a grid container with n items 10px high, in a body
// without margins, and returns the container and its items.
func autoFillGrid(t *testing.T, style string, n int) (article boxes.Box, items []boxes.Box) {
	t.Helper()
	_, article = gridPage(t, `<style>@page{size:500px 2000px} body{margin:0;font:10px/1 testfont}
      article>div{height:10px}</style><article style="display:grid;`+style+`">`+
		strings.Repeat("<div></div>", n)+`</article>`)
	return article, expectChildren(t, article, n)
}

func wantXs(t *testing.T, items []boxes.Box, want ...float64) {
	t.Helper()
	for i, w := range want {
		wantFloat(t, "item x", posX(items[i]), w)
	}
}

func TestGridAutoFillColumnsFitTheContainer(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "width:350px;grid-template-columns:repeat(auto-fill,100px)", 5)
	// 3 columns fit in 350px: the fourth item wraps to a second row.
	wantXs(t, items, 0, 100, 200, 0, 100)
	wantFloat(t, "wrapped item y", posY(items[3]), 10)
}

func TestGridAutoFillIncludesGapsInTheCount(t *testing.T) {
	noLogs(t)
	// 4 columns need 4*100 + 3*20 = 460px; 3 needs 340px.
	_, items := autoFillGrid(t, "width:459px;column-gap:20px;grid-template-columns:repeat(auto-fill,100px)", 4)
	wantXs(t, items, 0, 120, 240, 0)
	_, items = autoFillGrid(t, "width:460px;column-gap:20px;grid-template-columns:repeat(auto-fill,100px)", 4)
	wantXs(t, items, 0, 120, 240, 360)
}

func TestGridAutoFillWithMinmaxUsesTheMinimum(t *testing.T) {
	noLogs(t)
	article, items := autoFillGrid(t, "width:350px;grid-template-columns:repeat(auto-fill,minmax(100px,1fr))", 3)
	// 3 repetitions; the flexible maximum shares the free space.
	wantXs(t, items, 0, 350.0/3, 700.0/3)
	wantFloat(t, "article width", boxWidth(article), 350)
}

func TestGridAutoFillRepeatsAtLeastOnce(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "width:30px;grid-template-columns:repeat(auto-fill,100px)", 2)
	wantXs(t, items, 0, 0)
}

func TestGridAutoFillBetweenFixedTracks(t *testing.T) {
	noLogs(t)
	// 50px before and 30px after leave 270px: 2 repetitions of 100px.
	_, items := autoFillGrid(t, "width:350px;grid-template-columns:50px repeat(auto-fill,100px) 30px", 4)
	wantXs(t, items, 0, 50, 150, 250)
}

func TestGridAutoFillRows(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "height:95px;row-gap:5px;grid-auto-flow:column;grid-template-rows:repeat(auto-fill,20px)", 5)
	// 20n + 5(n-1) <= 95 gives 4 rows; the fifth item starts a second column.
	wantFloat(t, "item 4 y", posY(items[3]), 75)
	wantFloat(t, "item 5 y", posY(items[4]), 0)
	if posX(items[4]) <= posX(items[0]) {
		t.Errorf("fifth item x = %v, want a second column", posX(items[4]))
	}
}

func TestGridAutoFillRowsWithoutDefiniteHeightRepeatsOnce(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "grid-auto-flow:column;grid-template-rows:repeat(auto-fill,20px)", 3)
	wantFloat(t, "item 2 y", posY(items[1]), 0)
}

func TestGridAutoFillRowsUseMaxHeight(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "max-height:50px;grid-auto-flow:column;grid-template-rows:repeat(auto-fill,20px)", 3)
	wantFloat(t, "item 2 y", posY(items[1]), 20)
	wantFloat(t, "item 3 y", posY(items[2]), 0)
}

// itemX lays out one item with the given placement style in a grid of the
// given columns, 400px wide, and returns its x position.
func itemX(t *testing.T, columns, placement string) float64 {
	t.Helper()
	_, article := gridPage(t, `<style>@page{size:500px 500px} body{margin:0;font:10px/1 testfont}</style>
      <article style="display:grid;width:400px;grid-template-columns:`+columns+`">
      <div style="height:10px;`+placement+`"></div></article>`)
	return posX(expectChildren(t, article, 1)[0])
}

// An auto repeat gives the same lines, with the same names, as the repeat()
// with the count that fits.
func TestGridAutoFillLinesMatchAFixedRepeat(t *testing.T) {
	noLogs(t)
	for _, placement := range []string{
		"grid-column-start:col",
		"grid-column-start:col 2",
		"grid-column-start:col 4",
		"grid-column:col 3 / span 1",
		"grid-column:col / span col 2",
		"grid-column:4 / 5",
		"grid-column:-2 / -1",
		"grid-column:-3",
		"grid-column:2",
		"grid-column:2 / span 2",
		"grid-column:6",
	} {
		want := itemX(t, "repeat(4,[col] 100px)", placement)
		if got := itemX(t, "repeat(auto-fill,[col] 100px)", placement); got != want {
			t.Errorf("%s: x = %v, want %v", placement, got, want)
		}
	}
}

func TestGridAutoFillPlacementByLineNumber(t *testing.T) {
	noLogs(t)
	for placement, want := range map[string]float64{
		"grid-column:4 / 5": 300,
		"grid-column:2":     100,
		"grid-column:3 / 4": 200,
	} {
		if got := itemX(t, "repeat(auto-fill,100px)", placement); got != want {
			t.Errorf("%s: x = %v, want %v", placement, got, want)
		}
	}
}

// When the items fill every repetition, auto-fit has no empty track to
// collapse and places them as auto-fill does, without a warning.
func TestGridAutoFitWithEveryTrackFilledPlacesLikeAutoFill(t *testing.T) {
	noLogs(t)
	_, items := autoFillGrid(t, "width:350px;grid-template-columns:repeat(auto-fit,100px)", 4)
	wantXs(t, items, 0, 100, 200, 0)
}

// A repeat of a tiny track in a huge container must not make millions of
// tracks: the axis keeps within maxGridTracks.
func TestGridAutoFillHostileRepetitionsAreBounded(t *testing.T) {
	const items = 20000
	pages, err := paginateWithin(t, 20*time.Second*raceSlowdown, `<style>@page{size:100px 100px} body{margin:0;font:1px/1 testfont}</style>
      <div style="display:grid;width:1000000000px;grid-template-columns:repeat(auto-fill,0.01px) repeat(2,1px);grid-auto-rows:1px">`+
		strings.Repeat("<i></i>", items)+`</div>`)
	if err != nil {
		t.Fatal(err)
	}
	_, body := pageBody(t, onlyPage(t, pages))
	grid := expectChildren(t, body, 1)[0]
	if h := boxHeight(grid); h > 2*maxGridTracks {
		t.Errorf("grid height = %v", h)
	}
	for _, n := range []int{1, 3, 100} {
		got := (autoSpace{definite: true, size: 1e12}).autoRepetitions(autoFillTemplate(n))
		if got*n > maxGridTracks {
			t.Errorf("%d tracks per repetition give %d tracks", n, got*n)
		}
	}
}

func autoFillTemplate(tracks int) props.GridTemplate {
	rep := props.GridItem{Kind: props.GridRepeat, Auto: "auto-fill"}
	for range tracks {
		rep.Items = append(rep.Items, props.GridItem{Kind: props.GridTrack, Track: props.TrackSize{Breadth: props.Px(0.01)}})
	}
	return props.GridTemplate{Items: []props.GridItem{rep}}
}
