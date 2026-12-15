package pdfgen_test

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// bm is a bookmark of a page, which is open.
func bm(level int, label string, x, y float64) pdfgen.Bookmark {
	return pdfgen.Bookmark{Level: level, Label: label, X: x, Y: y, State: "open"}
}

// node is an open entry of the outline.
func node(label string, page int, x, y float64, children ...pdfgen.BookmarkNode) pdfgen.BookmarkNode {
	return pdfgen.BookmarkNode{Label: label, Page: page, X: x, Y: y, Children: children, State: "open"}
}

// docRound removes the errors of floating point arithmetic of a position.
func docRound(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func TestBookmarks(t *testing.T) {
	tests := []struct {
		name       string
		html       string
		byPage     [][]pdfgen.Bookmark
		tree       []pdfgen.BookmarkNode
		roundPoint bool
	}{
		{
			name: "levels over two pages",
			html: `
        <style>h1, h2, h3, h4 { height: 10px }</style>
        <h1>a</h1>
        <h4 style="page-break-after: always">b</h4>
        <h3 style="position: relative; top: 2px; left: 3px">c</h3>
        <h2>d</h2>
        <h1>e</h1>
    `,
			byPage: [][]pdfgen.Bookmark{
				{bm(1, "a", 0, 0), bm(4, "b", 0, 10)},
				{bm(3, "c", 3, 2), bm(2, "d", 0, 10), bm(1, "e", 0, 20)},
			},
			tree: []pdfgen.BookmarkNode{
				node("a", 0, 0, 0,
					node("b", 0, 0, 10),
					node("c", 1, 3, 2),
					node("d", 1, 0, 10)),
				node("e", 1, 0, 20),
			},
		},
		{
			name: "titles over two pages",
			html: `
        <style>
            h1, h2, h3, span { height: 90px; margin: 0 0 10px 0 }
        </style>
        <h1>Title 1</h1>
        <h1>Title 2</h1>
        <h2 style="position: relative; left: 20px">Title 3</h2>
        <h2>Title 4</h2>
        <h3>Title 5</h3>
        <span style="display: block; page-break-before: always"></span>
        <h2>Title 6</h2>
        <h1>Title 7</h1>
        <h2>Title 8</h2>
        <h3>Title 9</h3>
        <h1>Title 10</h1>
        <h2>Title 11</h2>
    `,
			byPage: [][]pdfgen.Bookmark{
				{
					bm(1, "Title 1", 0, 0),
					bm(1, "Title 2", 0, 100),
					bm(2, "Title 3", 20, 200),
					bm(2, "Title 4", 0, 300),
					bm(3, "Title 5", 0, 400),
				}, {
					bm(2, "Title 6", 0, 100),
					bm(1, "Title 7", 0, 200),
					bm(2, "Title 8", 0, 300),
					bm(3, "Title 9", 0, 400),
					bm(1, "Title 10", 0, 500),
					bm(2, "Title 11", 0, 600),
				},
			},
			tree: []pdfgen.BookmarkNode{
				node("Title 1", 0, 0, 0),
				node("Title 2", 0, 0, 100,
					node("Title 3", 0, 20, 200),
					node("Title 4", 0, 0, 300,
						node("Title 5", 0, 0, 400)),
					node("Title 6", 1, 0, 100)),
				node("Title 7", 1, 0, 200,
					node("Title 8", 1, 0, 300,
						node("Title 9", 1, 0, 400))),
				node("Title 10", 1, 0, 500,
					node("Title 11", 1, 0, 600)),
			},
		},
		{
			name: "skipped levels",
			html: `
        <style>* { height: 10px }</style>
        <h2>A</h2> <p>depth 1</p>
        <h4>B</h4> <p>depth 2</p>
        <h2>C</h2> <p>depth 1</p>
        <h3>D</h3> <p>depth 2</p>
        <h4>E</h4> <p>depth 3</p>
    `,
			byPage: [][]pdfgen.Bookmark{{
				bm(2, "A", 0, 0),
				bm(4, "B", 0, 20),
				bm(2, "C", 0, 40),
				bm(3, "D", 0, 60),
				bm(4, "E", 0, 80),
			}},
			tree: []pdfgen.BookmarkNode{
				node("A", 0, 0, 0,
					node("B", 0, 0, 20)),
				node("C", 0, 0, 40,
					node("D", 0, 0, 60,
						node("E", 0, 0, 80))),
			},
		},
		{
			name: "skipped levels that come back",
			html: `
        <style>* { height: 10px; font-size: 0 }</style>
        <h2>A</h2> <p>h2 depth 1</p>
        <h4>B</h4> <p>h4 depth 2</p>
        <h3>C</h3> <p>h3 depth 2</p>
        <h5>D</h5> <p>h5 depth 3</p>
        <h1>E</h1> <p>h1 depth 1</p>
        <h2>F</h2> <p>h2 depth 2</p>
        <h2>G</h2> <p>h2 depth 2</p>
        <h4>H</h4> <p>h4 depth 3</p>
        <h1>I</h1> <p>h1 depth 1</p>
    `,
			byPage: [][]pdfgen.Bookmark{{
				bm(2, "A", 0, 0),
				bm(4, "B", 0, 20),
				bm(3, "C", 0, 40),
				bm(5, "D", 0, 60),
				bm(1, "E", 0, 70),
				bm(2, "F", 0, 90),
				bm(2, "G", 0, 110),
				bm(4, "H", 0, 130),
				bm(1, "I", 0, 150),
			}},
			tree: []pdfgen.BookmarkNode{
				node("A", 0, 0, 0,
					node("B", 0, 0, 20),
					node("C", 0, 0, 40,
						node("D", 0, 0, 60))),
				node("E", 0, 0, 70,
					node("F", 0, 0, 90),
					node("G", 0, 0, 110,
						node("H", 0, 0, 130))),
				node("I", 0, 0, 150),
			},
		},
		{
			name:   "non-ASCII label",
			html:   `<h1>é`,
			byPage: [][]pdfgen.Bookmark{{bm(1, "é", 0, 0)}},
			tree:   []pdfgen.BookmarkNode{node("é", 0, 0, 0)},
		},
		{
			name: "translated",
			html: `
        <h1 style="transform: translateX(50px)">!
    `,
			byPage: [][]pdfgen.Bookmark{{bm(1, "!", 50, 0)}},
			tree:   []pdfgen.BookmarkNode{node("!", 0, 50, 0)},
		},
		{
			name: "label from an attribute",
			html: `
        <style>
          img { display: block; bookmark-label: attr(alt); bookmark-level: 1 }
        </style>
        <img src="%s" alt="Chocolate" />
    `,
			byPage: [][]pdfgen.Bookmark{{bm(1, "Chocolate", 0, 0)}},
			tree:   []pdfgen.BookmarkNode{node("Chocolate", 0, 0, 0)},
		},
		{
			name: "rotated and translated",
			html: `
        <h1 style="transform-origin: 0 0;
                   transform: rotate(90deg) translateX(50px)">!
    `,
			byPage:     [][]pdfgen.Bookmark{{bm(1, "!", 0, 50)}},
			tree:       []pdfgen.BookmarkNode{node("!", 0, 0, 50)},
			roundPoint: true,
		},
		{
			name: "rotated parent",
			html: `
        <body style="transform-origin: 0 0; transform: rotate(90deg)">
        <h1 style="transform: translateX(50px)">!
    `,
			byPage:     [][]pdfgen.Bookmark{{bm(1, "!", 0, 50)}},
			tree:       []pdfgen.BookmarkNode{node("!", 0, 0, 50)},
			roundPoint: true,
		},
		{
			name: "skewed",
			html: `
        <body>
        <h1 style="width: 10px; line-height: 10px;
                   transform: skew(45deg, 45deg)">!
    `,
			byPage:     [][]pdfgen.Bookmark{{bm(1, "!", -5, -5)}},
			tree:       []pdfgen.BookmarkNode{node("!", 0, -5, -5)},
			roundPoint: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			source := tt.html
			if strings.Contains(source, "%s") {
				source = fmt.Sprintf(source, testutil.ResourceURL(t, "pattern.png"))
			}
			// The base URL makes the document a local file, which may
			// load the image.
			document := docRender(t, fakeHTML(t, source, pdfgen.WithBaseURL(testutil.ResourceURL(t, ""))), pdfgen.Options{})
			round := func(bookmarks []pdfgen.Bookmark) []pdfgen.Bookmark {
				out := append([]pdfgen.Bookmark(nil), bookmarks...)
				if tt.roundPoint {
					for i := range out {
						out[i].X, out[i].Y = docRound(out[i].X), docRound(out[i].Y)
					}
				}
				return out
			}
			var got [][]pdfgen.Bookmark
			for _, page := range document.Pages {
				got = append(got, round(page.Bookmarks))
			}
			if !reflect.DeepEqual(got, tt.byPage) {
				t.Errorf("bookmarks by page = %+v\nwant %+v", got, tt.byPage)
			}
			tree := document.Outline(pdfgen.OutlineOptions{})
			if tt.roundPoint {
				docRoundTree(tree)
			}
			if !reflect.DeepEqual(tree, tt.tree) {
				t.Errorf("tree = %+v\nwant %+v", tree, tt.tree)
			}
		})
	}
}

func docRoundTree(nodes []pdfgen.BookmarkNode) {
	for i := range nodes {
		nodes[i].X, nodes[i].Y = docRound(nodes[i].X), docRound(nodes[i].Y)
		docRoundTree(nodes[i].Children)
	}
}

func TestBookmarkTreeScalesAndFlipsPositions(t *testing.T) {
	document := docRender(t, fakeHTML(t, `
		<style>@page { size: 100px } h1 { margin: 0; height: 10px }</style>
		<h1>a</h1><h1 style="margin-top: 20px">b</h1>`), pdfgen.Options{})
	tests := []struct {
		name      string
		scale     float64
		transform bool
		want      [2][2]float64
	}{
		{"default scale", 0, false, [2][2]float64{{0, 0}, {0, 30}}},
		{"scaled", 2, false, [2][2]float64{{0, 0}, {0, 60}}},
		{"flipped", 0, true, [2][2]float64{{0, 100}, {0, 70}}},
		{"scaled and flipped", 2, true, [2][2]float64{{0, 200}, {0, 140}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree := document.Outline(pdfgen.OutlineOptions{Scale: tt.scale, PDFCoordinates: tt.transform})
			if len(tree) != 2 {
				t.Fatalf("tree has %d entries, want 2", len(tree))
			}
			if old := document.BookmarkTree(tt.scale, tt.transform); !reflect.DeepEqual(old, tree) {
				t.Errorf("BookmarkTree gives %v, Outline %v", old, tree)
			}
			for i, n := range tree {
				if n.X != tt.want[i][0] || n.Y != tt.want[i][1] {
					t.Errorf("entry %d is at (%g, %g), want %v", i, n.X, n.Y, tt.want[i])
				}
			}
		})
	}
}

func TestBookmarkStateIsKept(t *testing.T) {
	document := docRender(t, fakeHTML(t, `
		<style>h1 { bookmark-state: closed }</style>
		<h1>a</h1><h2 style="bookmark-state: open">b</h2>`), pdfgen.Options{})
	if got := document.Pages[0].Bookmarks[0].State; got != "closed" {
		t.Errorf("state of the bookmark = %q, want closed", got)
	}
	tree := document.Outline(pdfgen.OutlineOptions{Scale: 1})
	if len(tree) != 1 || tree[0].State != "closed" {
		t.Fatalf("tree = %+v", tree)
	}
	if len(tree[0].Children) != 1 || tree[0].Children[0].State != "open" {
		t.Errorf("children = %+v, want one open entry", tree[0].Children)
	}
}
