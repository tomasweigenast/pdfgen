package layout

import (
	"fmt"
	"math"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// maxFootnoteNesting is the number of footnotes called from one another
// that are laid out. The footnotes that a footnote calls are laid out while
// its area is, and each level keeps a copy of the area: the time and the
// memory grow as the square of the depth, and 500 levels of 50 bytes, the
// depth that the HTML parser allows, took more than 4 GB. Footnotes nested
// deeper are left out.
const maxFootnoteNesting = 16

// maxPageFootnotes is the number of footnotes that stay on one page. Laying
// out a footnote lays out all those of the page again, so the work for a page
// grows as the square of their number, and footnotes that take no room never
// fill it: 1000 footnote calls in 55 kB took 3 GB. A page that is full of
// footnotes holds a few dozen, so the limit does not show in ordinary
// documents. The footnotes beyond it go to the following pages, as those that
// do not fit do.
const maxPageFootnotes = 32

// maxFootnoteAreaLayouts is the number of times the footnote area of a page is
// laid out. A footnote in columns balances its columns in several passes, a
// footnote that calls another one lays the area out again from inside the
// layout of the area, and both multiply: two footnotes in columns, one
// calling the other, laid the area out more than 60 000 times in five
// seconds and went through 4 GB. A page of ordinary footnotes needs a few
// layouts for each of them, so 256 are enough for dozens of them. Once the limit is reached the area keeps what its
// last layout gave.
const maxFootnoteAreaLayouts = 256

// stalledPageFootnoteAreaLayouts is the number of layouts of the footnote
// area left to a page that follows pages ending where a recent page ended,
// whatever those used. Such pages are the same page again, up to
// maxStalledPages times: with the whole allowance each, a document of 300
// bytes whose nested footnotes in columns never fit allocated 1 GB before
// the layout gave up.
const stalledPageFootnoteAreaLayouts = 16

// layoutFootnote places a footnote in the footnote area of the current page
// and reports whether the area overflows.
func (ctx *Context) layoutFootnote(footnote boxes.Box) bool {
	if ctx.footnoteNesting >= maxFootnoteNesting {
		if i := slices.Index(ctx.Footnotes, footnote); i >= 0 {
			ctx.Footnotes = slices.Delete(ctx.Footnotes, i, i+1)
			logging.Warnf(ctx.logger(), "Footnote nested more than %d levels deep ignored", maxFootnoteNesting)
		}
		return false
	}
	if i := slices.Index(ctx.Footnotes, footnote); i >= 0 {
		ctx.Footnotes = slices.Delete(ctx.Footnotes, i, i+1)
	}
	if len(ctx.CurrentPageFootnotes) >= maxPageFootnotes {
		if !ctx.footnoteLimitWarned {
			ctx.footnoteLimitWarned = true
			logging.Warnf(ctx.logger(), "More than %d footnotes on a page: the others move to the following pages", maxPageFootnotes)
		}
		return true
	}
	ctx.CurrentPageFootnotes = append(ctx.CurrentPageFootnotes, footnote)
	return ctx.updateFootnoteArea()
}

// unlayoutFootnote takes a footnote back from the page and returns it to the
// list of footnotes waiting for a place.
func (ctx *Context) unlayoutFootnote(footnote boxes.Box) {
	if slices.Contains(ctx.Footnotes, footnote) {
		return
	}
	ctx.Footnotes = append(ctx.Footnotes, footnote)
	if i := slices.Index(ctx.CurrentPageFootnotes, footnote); i >= 0 {
		ctx.CurrentPageFootnotes = slices.Delete(ctx.CurrentPageFootnotes, i, i+1)
	} else if i := slices.Index(ctx.ReportedFootnotes, footnote); i >= 0 {
		ctx.ReportedFootnotes = slices.Delete(ctx.ReportedFootnotes, i, i+1)
	}
	ctx.updateFootnoteArea()
}

// reportFootnote moves a footnote of the current page to the next page.
func (ctx *Context) reportFootnote(footnote boxes.Box) {
	onPage := false
	if i := slices.Index(ctx.CurrentPageFootnotes, footnote); i >= 0 {
		ctx.CurrentPageFootnotes = slices.Delete(ctx.CurrentPageFootnotes, i, i+1)
		onPage = true
	}
	ctx.ReportedFootnotes = append(ctx.ReportedFootnotes, footnote)
	// The area only changes with a footnote that was on the page: one that
	// was never placed (see maxPageFootnotes) leaves it as it is.
	if onPage {
		ctx.updateFootnoteArea()
	}
}

// linesFootnotes returns, in tree order, the footnotes called from the lines
// that are among the given footnotes.
func linesFootnotes(lines []boxes.Box, among []boxes.Box) []boxes.Box {
	var footnotes []boxes.Box
	for _, line := range lines {
		for descendant := range boxes.Descendants(line, false) {
			if footnote := descendant.Base().Footnote(); footnote != nil && slices.Contains(among, footnote) {
				footnotes = append(footnotes, footnote)
			}
		}
	}
	return footnotes
}

// updateFootnoteArea lays out the footnotes of the current page, makes
// their area as high as they need and moves the bottom of the page above
// it. It reports whether the last footnote overflows the area. Without a
// footnote area there is nothing to update.
func (ctx *Context) updateFootnoteArea() bool {
	area := ctx.FootnoteArea
	if area == nil || ctx.footnoteNesting >= maxFootnoteNesting {
		return false
	}
	if ctx.footnoteAreaLayouts >= maxFootnoteAreaLayouts {
		if !ctx.footnoteWorkWarned {
			ctx.footnoteWorkWarned = true
			logging.Warnf(ctx.logger(), "Too much work to lay out the footnotes of a page: the footnote area is left as it is")
		}
		return false
	}
	ctx.footnoteAreaLayouts++
	if !area.Height.Auto && !ctx.InColumn {
		ctx.PageBottom += area.MarginHeight()
	}
	area.Children = slices.Clone(ctx.CurrentPageFootnotes)
	if len(area.Children) == 0 {
		area.Height = units.F(0)
		if !ctx.InColumn {
			ctx.PageBottom -= area.MarginHeight()
		}
		return false
	}
	if area.Page == nil {
		ctx.fail(fmt.Errorf("footnote area without a page"))
		return false
	}

	copied := boxes.CreateAnonymousBoxes(area.DeepCopy())
	ctx.footnoteNesting++
	laid := blockLevelLayout(ctx, copied, area.Page, blockOptions{
		BottomSpace: math.Inf(-1),
		PageIsEmpty: true,
	}).Box
	ctx.footnoteNesting--
	if laid == nil {
		return false
	}
	area.Height = laid.Base().Height
	if !ctx.InColumn {
		ctx.PageBottom -= laid.MarginHeight()
	}
	children := boxes.ChildrenOf(laid)
	if len(children) == 0 {
		return false
	}
	last := children[len(children)-1]
	lastBottom := last.Base().PositionY + last.MarginHeight() - last.Base().MarginBottom.V
	areaBottom := laid.Base().PositionY + laid.MarginHeight() - laid.Base().MarginBottom.V
	return lastBottom > areaBottom
}
