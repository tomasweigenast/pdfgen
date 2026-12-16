package layout

import (
	"context"
	"errors"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"log/slog"
	"math"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/counters"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// Context owns the mutable state and shared resources of document layout.
type Context struct {
	StyleFor          *cascade.StyleFor
	GetImage          images.Getter
	FontConfig        *fonts.FontConfiguration
	CounterStyle      *counters.Registry
	Targets           *targets.Collector
	ExcludedShapes    *[]boxes.Box
	StringSet         map[string]map[int][]string
	RunningElements   map[string]map[int][]boxes.Box
	CurrentPage       int
	Footnotes         []boxes.Box
	ReportedFootnotes []boxes.Box
	// CurrentPageFootnotes are the footnotes laid out on the current page.
	CurrentPageFootnotes []boxes.Box
	// flexGridWork is the work of the outermost flex or grid container being
	// laid out, nil outside one, and flexGridBaseUsed the part of
	// flexGridWorkBase that the outermost containers of the current pass of
	// the layout used.
	flexGridWork     *flexGridCount
	flexGridBaseUsed int
	// fragmentWork counts the items that the fragments of flex and grid
	// containers split across pages laid out in the current pass of the
	// layout, see maxFragmentWork.
	fragmentWork       int
	warnedFragmentWork bool
	// watchIntrinsicWidths, when set by tests, is told the number of
	// content widths remembered each time one is added.
	watchIntrinsicWidths func(int)
	// textSplits are the first lines split by splitFirstLine and
	// textWidths the line widths of the texts measured by textLineWidths.
	// splitAgain makes both work every split and measure out again, which
	// tests compare with the reused ones.
	textSplits map[textSplitKey]linebreak.SplitResult
	textWidths map[textKey]textLines
	splitAgain bool
	// wordWidths are the widths of the segments of the texts measured for
	// their min-content width, which repeat across boxes.
	wordWidths linebreak.WordWidths
	// footnoteAreaLayouts is the number of times the footnote area of the
	// current page was laid out, see maxFootnoteAreaLayouts, and
	// footnoteWorkWarned is set once the warning about the limit is given.
	footnoteAreaLayouts int
	footnoteWorkWarned  bool
	// stalledPages is the number of pages in a row, up to the previous
	// one, that ended where a recent page ended.
	stalledPages int
	// footnoteLimitWarned is set once the warning about maxPageFootnotes is
	// given, so that it is given once per document.
	footnoteLimitWarned bool
	// RenderedNotes are the notes already laid out on previous pages.
	RenderedNotes []boxes.Box
	FootnoteArea  *boxes.FootnoteAreaBox
	PageBottom    float64
	Builder       *boxes.Builder
	Text          *linebreak.Context
	PageMaker     []PageMaker
	ForcedBreak   bool
	InColumn      bool

	tables          map[*boxes.TableBox]tableWidths
	bfcStack        []*bfcFrame
	bfcFrames       map[boxes.Box]*bfcFrame
	brokenOutOfFlow []brokenOutOfFlow
	// leaderCopies counts the copies of leader texts made in the current
	// pass of the layout, to bound them (see maxLeaderCopiesPerPass);
	// leaderCopiesLimit lowers that limit in tests.
	leaderCopies, leaderCopiesLimit int
	// intrinsicWidths keeps the content widths of inline-blocks measured in
	// the current pass of the layout (see cachedIntrinsicWidth).
	intrinsicWidths map[intrinsicKey]float64
	// measures keeps the measures of flex and grid items and the content
	// widths of containers made in the current pass of the layout (see
	// measureCache).
	measures measureCache
	err      error
	// Cancel, when not nil, stops the layout once it is done: Err
	// returns its error.
	Cancel context.Context

	// repeatedBoxes counts the boxes that pages repeat, up to
	// maxRepeatedBoxes; repeatedBoxesLimit lowers that limit in tests.
	repeatedBoxes, repeatedBoxesLimit int
	repeatedBoxesWarned               bool
	// footnoteNesting is the number of footnote areas being laid out, and
	// columnNesting the number of multi-column containers.
	footnoteNesting, columnNesting int
	// nestedColumnPasses is the number of times the multi-column containers
	// inside the outermost one being laid out rendered their columns, see
	// maxNestedColumnPasses.
	nestedColumnPasses int

	// frame is the writing mode of the frame the document is laid out in
	// (see vertical.go), islandWidth the width of the content of the
	// current page that the boxes laid out horizontally in a vertical
	// document get, and islandWarned is set once they are reported.
	frame        computed.WritingMode
	islandWidth  float64
	islandWarned bool

	// document is the laid out document, elementIDs its elements by id, and
	// maskSVGs the images of its svg elements that hold the mask elements
	// referenced by mask-image (see maskElement).
	document   *html.Document
	elementIDs map[string]*html.Element
	maskSVGs   map[*html.Element]maskSource
}

type bfcFrame struct {
	Root           boxes.Box
	Shapes         []boxes.Box
	SuppressFloats bool
}

type brokenOutOfFlow struct {
	Fragment, Original, ContainingBlock, BFCRoot boxes.Box
	ResumeAt                                     ResumeAt
}

// logger returns the logger of the rendering, nil for logging.Logger.
func (c *Context) logger() *slog.Logger {
	if c == nil || c.Builder == nil {
		return nil
	}
	return c.Builder.Logger
}

// NewContext shares the resources used to build the document's box tree.
func NewContext(builder *boxes.Builder) *Context {
	ctx := &Context{
		Builder:         builder,
		StringSet:       make(map[string]map[int][]string),
		RunningElements: make(map[string]map[int][]boxes.Box),
		bfcFrames:       make(map[boxes.Box]*bfcFrame),
		tables:          make(map[*boxes.TableBox]tableWidths),
	}
	if builder == nil || builder.StyleFor == nil {
		ctx.err = errors.New("layout requires a builder with computed styles")
		return ctx
	}
	ctx.StyleFor = builder.StyleFor
	ctx.GetImage = builder.GetImage
	ctx.FontConfig = builder.StyleFor.Context().FontConfig
	ctx.CounterStyle = &builder.CounterStyle
	ctx.Targets = builder.Targets
	ctx.Text = linebreak.NewContextShaper(ctx.FontConfig, builder.Shaper)
	ctx.Footnotes = slices.Clone(builder.Footnotes)
	return ctx
}

// Err returns the first fatal layout or resource error.
func (ctx *Context) Err() error {
	if ctx.err != nil {
		return ctx.err
	}
	if ctx.Cancel != nil {
		if err := ctx.Cancel.Err(); err != nil {
			return err
		}
	}
	if ctx.Builder != nil {
		return ctx.Builder.Err()
	}
	return nil
}

// CreateBFC starts a formatting context, retaining exclusions restored from
// a continuation of the same root on a previous page.
func (ctx *Context) CreateBFC(root boxes.Box, shapes []boxes.Box) {
	if ctx.bfcFrames == nil {
		ctx.bfcFrames = make(map[boxes.Box]*bfcFrame)
	}
	frame := ctx.bfcFrames[root]
	if frame == nil {
		frame = &bfcFrame{Root: root, Shapes: slices.Clone(shapes)}
		ctx.bfcFrames[root] = frame
	}
	ctx.bfcStack = append(ctx.bfcStack, frame)
	ctx.ExcludedShapes = &frame.Shapes
}

// FinishBFC includes the context's floats in an auto-height root and restores
// the enclosing context's exclusions.
func (ctx *Context) FinishBFC(root boxes.Box) {
	if len(ctx.bfcStack) == 0 {
		return
	}
	frame := ctx.bfcStack[len(ctx.bfcStack)-1]
	if root != nil && root.Base().Style.Height().IsAutoSize() && len(frame.Shapes) != 0 {
		boxBottom := root.ContentBoxY() + root.Base().Height.V
		bottom := boxBottom
		for _, shape := range frame.Shapes {
			bottom = max(bottom, shape.Base().PositionY+shape.MarginHeight())
		}
		root.Base().Height = units.F(root.Base().Height.V + (bottom - boxBottom))
	}
	delete(ctx.bfcFrames, frame.Root)
	ctx.bfcStack = ctx.bfcStack[:len(ctx.bfcStack)-1]
	ctx.ExcludedShapes = nil
	if len(ctx.bfcStack) > 0 {
		ctx.ExcludedShapes = &ctx.bfcStack[len(ctx.bfcStack)-1].Shapes
	}
}

// OverflowsPage compares a position to the available page bottom, allowing
// the relative rounding error accumulated by sums of CSS lengths.
func (ctx *Context) OverflowsPage(bottomSpace, positionY float64) bool {
	return overflows(ctx.PageBottom-bottomSpace, positionY)
}

// overflows reports whether a position is below a bottom, allowing for the
// relative error that sums of CSS lengths accumulate. The allowance is
// relative to the size of the bottom: scaling a bottom above the top of the
// page, as negative page margins put it, would move it further up instead,
// and nothing would end exactly at it. An infinite bottom, which an
// infinite or minus infinite bottom space gives, takes no allowance.
func overflows(bottom, positionY float64) bool {
	if math.IsInf(bottom, 0) {
		return positionY > bottom
	}
	return positionY > bottom+math.Abs(bottom)*1e-9
}

// StringSetFor selects the named strings used by a page margin box.
func (ctx *Context) StringSetFor(page *boxes.PageBox, name, keyword string) []string {
	return namedValuesFor(ctx.StringSet[name], page, ctx.CurrentPage, name, keyword)
}

// RunningElementFor selects the running elements used by a page margin box
// or a note area. Asking for a name registers it, so that the page maker
// sees elements stored later under that name as a change of content and
// lays the page out again.
func (ctx *Context) RunningElementFor(page *boxes.PageBox, name, keyword string) []boxes.Box {
	if ctx.RunningElements == nil {
		ctx.RunningElements = make(map[string]map[int][]boxes.Box)
	}
	if ctx.RunningElements[name] == nil {
		ctx.RunningElements[name] = make(map[int][]boxes.Box)
	}
	return namedValuesFor(ctx.RunningElements[name], page, ctx.CurrentPage, name, keyword)
}

func namedValuesFor[T any](
	store map[int][]T,
	page *boxes.PageBox,
	currentPage int,
	name string,
	keyword string,
) []T {
	if current := store[currentPage]; len(current) != 0 {
		switch keyword {
		case "first":
			return []T{current[0]}
		case "last":
			return []T{current[len(current)-1]}
		case "first-except":
			return nil
		case "all-once":
			return slices.Clone(current)
		case "start":
			for element := boxes.Box(page); element != nil; {
				for _, assignment := range element.Base().Style.StringSet() {
					if assignment.Name == name {
						return []T{current[0]}
					}
				}
				children := boxes.ChildrenOf(element)
				if len(children) == 0 {
					break
				}
				element = children[0]
			}
		}
	}
	if keyword != "all-once" {
		for previous := currentPage - 1; previous > 0; previous-- {
			if values := store[previous]; len(values) != 0 {
				return []T{values[len(values)-1]}
			}
		}
	}
	return nil
}

var _ boxes.PageContext = (*Context)(nil)

// CreateFlexBFC starts the formatting context of a flex container. Floats
// inside its items are not added to the exclusions of the container, so
// that the items do not move one another (CSS Flexbox 1 §4).
func (ctx *Context) CreateFlexBFC(root boxes.Box) {
	ctx.CreateBFC(root, nil)
	ctx.bfcStack[len(ctx.bfcStack)-1].SuppressFloats = true
}
