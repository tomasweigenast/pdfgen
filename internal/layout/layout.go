package layout

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// maxLayoutLoops is the number of passes over the document that layout does
// before it accepts counters that keep changing.
const maxLayoutLoops = 8

// initializePageMaker collects the state of the pagination that page based
// counters need: for each page, where it starts and what its counters are.
func initializePageMaker(ctx *Context, root boxes.Box) {
	style := root.Base().Style
	ltr := style.Direction() == "ltr"

	// The text direction and the writing mode should decide the side of the
	// first page (CSS Paged Media 3 §3.2).
	var rightPage bool
	switch style.BreakBefore() {
	case "right":
		rightPage = true
	case "left":
		rightPage = false
	case "recto":
		rightPage = ltr
	case "verso":
		rightPage = !ltr
	default:
		rightPage = ltr
	}
	start, _ := root.PageValues()

	// Pages have no element to open quotes or counter scopes, but updating
	// their counters shares the code of the box tree, which wants a state.
	// The number of pages is unknown until the layout ends and may change
	// while pages are made again, so it starts empty.
	state := PageState{Build: &boxes.State{
		CounterValues: targets.CounterValues{"pages": {0}},
		CounterScopes: []map[string]bool{{"pages": true}},
	}}
	ctx.PageMaker = []PageMaker{{
		NextPage:  PageBreak{Break: "any", Page: &start},
		RightPage: rightPage,
		State:     state,
	}}
}

// maxRepeatedBoxes is the number of boxes that the pages of a document may
// repeat: the copies of position: fixed boxes laid out on the other pages,
// and the content of margin boxes, running elements and named strings
// included. Every page repeats them, so they grow as the product of the
// number of pages and of their size: a 15 kB document with a fixed box on
// each of its 1000 pages asks for a million copies. A repeated box costs
// about 4 kB until the document is written, and its text about 125 bytes a
// character, which repeatedTextBytes counts as boxes: 2^19 boxes keep them
// near 2 GB, and a document of maxPages pages may repeat 32 boxes on each.
// Past the limit, the following pages get neither the fixed boxes of the
// other pages nor margin boxes, and the flow of the document is kept.
const maxRepeatedBoxes = 1 << 19

// repeatedTextBytes is the length of text counted as one more repeated box:
// sixteen margin boxes of a thousand letters on each of 2000 pages, 20 kB
// of a document, took more than 4 GB as 48 boxes a page.
const repeatedTextBytes = 32

// fixedBox is a position: fixed box and the index of the page it belongs to.
type fixedBox struct {
	page int
	box  boxes.Box
}

// fixedBoxesOf lists the position: fixed boxes of the pages, in page order.
func fixedBoxesOf(pages []*boxes.PageBox) []fixedBox {
	var fixed []fixedBox
	for i, page := range pages {
		for _, box := range page.FixedBoxes {
			fixed = append(fixed, fixedBox{page: i, box: box})
		}
	}
	return fixed
}

// layoutFixedBoxes lays out the position: fixed boxes of pages on another
// page, along with the boxes positioned inside them (CSS Positioned Layout 3
// §3.2: fixed boxes are repeated on every page).
func layoutFixedBoxes(ctx *Context, fixed []fixedBox, containing *boxes.PageBox) []boxes.Box {
	var laid []boxes.Box
	for _, entry := range fixed {
		box := entry.box
		// Replaced boxes are not copied during layout, and each page
		// needs its own.
		if _, ok := box.(boxes.Replaced); ok {
			box = box.Copy()
		}
		// Absolute boxes inside fixed boxes are children of the fixed
		// box, even when they are fixed themselves.
		var nested []*boxes.AbsolutePlaceholder
		fragment, _ := absoluteBoxLayout(ctx, box, containing, &nested, math.Inf(-1), nil)
		if fragment != nil {
			laid = append(laid, fragment)
		}
		for len(nested) != 0 {
			var more []*boxes.AbsolutePlaceholder
			for _, placeholder := range nested {
				absoluteLayout(ctx, placeholder, containing, &more, math.Inf(-1), nil)
			}
			nested = more
		}
	}
	return laid
}

// countRepeatedBoxes adds the boxes of repeated content to the count of the
// document.
func countRepeatedBoxes(ctx *Context, repeated []boxes.Box) {
	for _, box := range repeated {
		for descendant := range boxes.Descendants(box, true) {
			ctx.repeatedBoxes++
			if text, ok := descendant.(*boxes.TextBox); ok {
				ctx.repeatedBoxes += len(text.Text) / repeatedTextBytes
			}
		}
	}
}

// mayRepeatBoxes reports whether the pages may still repeat content, and
// warns once when they may not.
func mayRepeatBoxes(ctx *Context) bool {
	limit := maxRepeatedBoxes
	if ctx.repeatedBoxesLimit > 0 {
		limit = ctx.repeatedBoxesLimit
	}
	if ctx.repeatedBoxes <= limit {
		return true
	}
	if !ctx.repeatedBoxesWarned {
		ctx.repeatedBoxesWarned = true
		logging.Warnf(ctx.logger(), "The pages repeat more than %d boxes of fixed boxes, margin boxes and running elements: "+
			"the following pages do not repeat them", limit)
	}
	return false
}

// LayoutDocument lays out a whole document: the line breaks, the page breaks
// and the size and position of every box. Counters that depend on pagination
// may need several passes, up to maxLoops, which is 8 when it is not
// positive. The root box is the root of the box tree, which is kept intact:
// the pages are made from it. The error is the first fatal error of the
// layout.
func LayoutDocument(doc *html.Document, root boxes.Box, ctx *Context, maxLoops int) ([]*boxes.PageBox, error) {
	if maxLoops <= 0 {
		maxLoops = maxLayoutLoops
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("layout: %w", err)
	}
	ctx.document = doc
	initializePageMaker(ctx, root)
	var styles *computed.Context
	if ctx.frame = documentFrame(root); ctx.frame.Vertical() {
		styles = root.Base().Style.Context()
		styles.SetLayoutFrame(ctx.frame)
		defer styles.SetLayoutFrame(computed.HorizontalTB)
		substituteIslands(ctx, root)
	}

	var pages []*boxes.PageBox
	var originalFootnotes []boxes.Box
	actualTotalPages := 0
	for loop := 0; loop < maxLoops; loop++ {
		if loop > 0 {
			ctx.Footnotes = slices.Clone(originalFootnotes)
		}
		initialTotalPages := actualTotalPages
		ctx.leaderCopies = 0
		ctx.flexGridBaseUsed = 0
		ctx.fragmentWork = 0
		ctx.forgetIntrinsicWidths()
		if loop == 0 {
			originalFootnotes = slices.Clone(ctx.Footnotes)
		}
		pages = makeAllPages(ctx, root, pages)
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("layout: %w", err)
		}
		actualTotalPages = len(pages)

		// Check whether another round is required.
		reloopContent, reloopPages := false, false
		for i := range ctx.PageMaker {
			entry := &ctx.PageMaker[i]
			entry.State.Build.CounterValues["pages"] = []int{actualTotalPages}
			if entry.Remake.ContentChanged {
				reloopContent = true
			}
			if entry.Remake.PagesWanted {
				reloopPages = initialTotalPages != actualTotalPages
			}
		}
		if !reloopContent && !reloopPages {
			break
		}
	}

	collectPageContent(ctx, pages)

	fixed := fixedBoxesOf(pages)
	for i, page := range pages {
		root := page.Children[0]
		// The fixed boxes of the pages before this one come first, those
		// of the pages after it last.
		split, _ := slices.BinarySearchFunc(fixed, i, func(entry fixedBox, page int) int { return entry.page - page })
		end := split
		for end < len(fixed) && fixed[end].page == i {
			end++
		}
		var before, after []boxes.Box
		if mayRepeatBoxes(ctx) {
			before = layoutFixedBoxes(ctx, fixed[:split], page)
			after = layoutFixedBoxes(ctx, fixed[end:], page)
			countRepeatedBoxes(ctx, before)
			countRepeatedBoxes(ctx, after)
		}
		rootChildren := make([]boxes.Box, 0, len(before)+len(boxes.ChildrenOf(root))+len(after))
		rootChildren = append(rootChildren, before...)
		rootChildren = append(rootChildren, boxes.ChildrenOf(root)...)
		rootChildren = append(rootChildren, after...)
		root.(boxes.Parent).ParentBase().Children = rootChildren
		ctx.CurrentPage = i + 1
		if ctx.frame.Vertical() {
			// Margin boxes and backgrounds are laid out on the page.
			physicalizePage(page, ctx.frame)
			styles.SetLayoutFrame(computed.HorizontalTB)
		}

		// The page maker keeps the state at the end of the page, which is
		// what its margin boxes show.
		state := ctx.PageMaker[ctx.CurrentPage].State
		children := []boxes.Box{root}
		for _, area := range page.Children[1:] {
			if len(boxes.ChildrenOf(area)) != 0 {
				children = append(children, area)
			}
		}
		if mayRepeatBoxes(ctx) {
			marginBoxes := makeMarginBoxes(ctx, page, state)
			countRepeatedBoxes(ctx, marginBoxes)
			children = append(children, marginBoxes...)
		}
		page.Children = children
		if err := layoutBackgrounds(page, ctx.GetImage, ctx.maskElement); err != nil {
			return nil, fmt.Errorf("layout: %w", err)
		}
		if ctx.frame.Vertical() {
			styles.SetLayoutFrame(ctx.frame)
		}
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("layout: %w", err)
		}
	}
	return pages, nil
}

// collectPageContent calculates the string-set and the bookmark-label that
// contain page based counters, once the pagination is final: they make no
// boxes, only appear in margin boxes and in the outline of the PDF. It also
// gathers the named strings of each page, and keeps only one bookmark for
// each original box.
func collectPageContent(ctx *Context, pages []*boxes.PageBox) {
	var seen, seenBefore, seenAfter []*html.Element
	for i, page := range pages {
		// The counters at the end of the page, with the final total.
		pageCounters := ctx.PageMaker[i+1].State.Build.CounterValues

		for child := range boxes.Descendants(page, false) {
			base := child.Base()
			if base.BookmarkLabel() != "" {
				checklist := &seen
				switch {
				case strings.HasSuffix(base.ElementTag, "::before"):
					checklist = &seenBefore
				case strings.HasSuffix(base.ElementTag, "::after"):
					checklist = &seenAfter
				}
				if slices.Contains(*checklist, base.Element) {
					base.SetBookmarkLabel("")
				} else {
					*checklist = append(*checklist, base.Element)
				}
			}

			if link := base.MissingLinkBox(); link != nil {
				refreshContentLists(ctx, child, link, pageCounters)
			}

			for _, item := range base.StringSet() {
				if ctx.StringSet[item.Name] == nil {
					ctx.StringSet[item.Name] = make(map[int][]string)
				}
				ctx.StringSet[item.Name][i+1] = append(ctx.StringSet[item.Name][i+1], item.Text)
			}
		}
	}
}

// refreshContentLists computes again the bookmark label and the named
// strings of the original box that child was made from, now that the page
// counters are known, and takes the results to the fragment.
func refreshContentLists(ctx *Context, child, link boxes.Box, pageCounters targets.CounterValues) {
	original := link.Base()
	base := child.Base()
	tokens := make([]string, 0, 1+len(original.Style.StringSet()))
	tokens = append(tokens, "bookmark-label")
	for _, entry := range original.Style.StringSet() {
		tokens = append(tokens, "string-set::"+entry.Name)
	}
	for _, token := range tokens {
		item := ctx.Targets.CounterItem(link, token)
		if item == nil {
			continue
		}
		if token == "bookmark-label" && base.BookmarkLabel() == "" {
			// A label removed as a repetition stays removed.
			continue
		}
		item.ParseAgain(pageCounters)
		if token == "bookmark-label" {
			base.SetBookmarkLabel(original.BookmarkLabel())
		}
	}
	// Computing a string again replaces the list of the original box, which
	// its fragments do not follow.
	if base != original {
		base.SetStringSet(slices.Clone(original.StringSet()))
	}
}
