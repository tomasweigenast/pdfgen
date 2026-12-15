package layout

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// maxFragmentWork bounds the items that flex and grid containers lay out
// again in a pass of the layout. Each fragment of a container that is split
// across pages lays out the items left for it, those that the following
// pages show included, so that a container of thousands of items split
// across hundreds of pages cost the square of its items: minutes for a few
// hundred kilobytes of HTML. Real documents split containers of a few
// thousand items at most, a small part of the budget. Past it, the next
// fragments of the containers are laid out as blocks, their items one after
// the other. It is a variable only so that tests can lower it.
var maxFragmentWork = 1 << 18

// blockFragmentKey marks the continuation of a flex or grid container laid
// out as a block: the continuation of the block is under it.
const blockFragmentKey = math.MinInt32

// blockFragment lays out the fragment of a block-level flex or grid
// container that continues where opts.SkipStack says as block, the
// container as asBlock gave it before its layout, and reports whether it
// did: when the previous fragment was laid out as a block, or when the
// remaining items, laid out again, would go past maxFragmentWork. skip
// returns the continuation of the container as a block from the
// continuation of the container, false when there is none; nil checks
// only the first case.
func blockFragment(ctx *Context, block *boxes.BlockBox, containing boxes.Box, opts blockOptions, remaining int, skip func() (ResumeAt, bool)) (BlockResult, bool) {
	if opts.SkipStack == nil || block == nil {
		return BlockResult{}, false
	}
	inner, ok := opts.SkipStack[blockFragmentKey]
	if !ok {
		if skip == nil {
			return BlockResult{}, false
		}
		ctx.fragmentWork += remaining
		if ctx.fragmentWork <= maxFragmentWork {
			return BlockResult{}, false
		}
		if inner, ok = skip(); !ok {
			return BlockResult{}, false
		}
		if !ctx.warnedFragmentWork {
			ctx.warnedFragmentWork = true
			logging.Warnf(block.Style.Logger(), "Flex and grid containers split across too many pages: the rest of them are laid out as blocks")
		}
	}
	opts.SkipStack = inner
	copied := *block
	result := blockBoxLayout(ctx, &copied, containing, opts)
	if result.ResumeAt != nil {
		result.ResumeAt = ResumeAt{blockFragmentKey: result.ResumeAt}
	}
	return result, true
}
