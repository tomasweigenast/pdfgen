package layout

import (
	"fmt"
	"math"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// tableWidths holds the intrinsic widths of a table and of its columns, the
// input of the automatic table layout (CSS 2.1 §17.5.2.2, with the
// min-content and max-content contributions of css-tables-3 §3).
type tableWidths struct {
	// min and max are the content widths of the table, and outerMin and
	// outerMax the same widths with the margins, borders and paddings of the
	// table wrapper and the table.
	min, max           float64
	outerMin, outerMax float64
	// columnMin and columnMax are the min-content and max-content widths of
	// each column.
	columnMin, columnMax []float64
	// percentages are the intrinsic percentage widths of the columns, and
	// constrained tells which columns have a width that is not a percentage.
	percentages []float64
	constrained []bool
	// spacing is the horizontal border spacing of the whole table.
	spacing float64
	// columnCells holds the cells that start in each column, from top to
	// bottom; it is empty when the table has no columns.
	columnCells [][]*boxes.TableCellBox
}

// maxTableColumns is the widest grid a table has. HTML limits one colspan to
// 1000 columns (HTML Standard §4.9.11), but a row of such cells would still
// make a grid tens of thousands of columns wide, and the grid has a slot for
// every row of every column. Cells that start beyond the last column are
// ignored, and cells that reach beyond it are cut, as for any row that has
// more columns than the table.
const maxTableColumns = 1000

// tableGridOf returns the cells of a table by row, with the grid of the
// table: a cell is in the row and the column where it starts. Slots covered
// by spanning cells are nil. The grid has at most maxTableColumns columns,
// and the cells that reach beyond them lose the columns they span there.
func tableGridOf(t *boxes.TableBox) (grid [][]*boxes.TableCellBox, width int) {
	height := 0
	row := 0
	for _, group := range t.Children {
		for _, rowBox := range boxes.ChildrenOf(group) {
			for _, child := range boxes.ChildrenOf(rowBox) {
				if cell, ok := child.(*boxes.TableCellBox); ok {
					if cell.GridX >= maxTableColumns {
						continue
					}
					cell.ColSpan = min(cell.ColSpan, maxTableColumns-cell.GridX)
					width = max(width, cell.GridX+cell.ColSpan)
					height = max(height, row+cell.RowSpan)
				}
			}
			row++
		}
	}
	grid = make([][]*boxes.TableCellBox, height)
	for y := range grid {
		grid[y] = make([]*boxes.TableCellBox, width)
	}
	row = 0
	for _, group := range t.Children {
		for _, rowBox := range boxes.ChildrenOf(group) {
			for _, child := range boxes.ChildrenOf(rowBox) {
				if cell, ok := child.(*boxes.TableCellBox); ok && cell.GridX < maxTableColumns {
					grid[row][cell.GridX] = cell
				}
			}
			row++
		}
	}
	return grid, width
}

// percentageContribution returns the percentage that a cell, a column or a
// column group contributes to the width of its column (dbaron's intrinsic
// percentage contribution).
func percentageContribution(box boxes.Box) float64 {
	style := box.Base().Style
	minimum := 0.0
	if length := style.MinWidth(); isPercentage(length) {
		minimum = length.Dimension.Value
	}
	maximum := math.Inf(1)
	if length := style.MaxWidth(); isPercentage(length) {
		maximum = length.Dimension.Value
	}
	width := 0.0
	if length := style.Width(); isPercentage(length) {
		width = length.Dimension.Value
	}
	return max(minimum, min(width, maximum))
}

// isPercentage reports whether a length is a plain percentage.
func isPercentage(length props.Length) bool {
	return !length.IsKeyword() && length.Calc == nil && length.Dimension.Unit == "%"
}

// constrainsWidth reports whether a width is set to something other than
// auto or a percentage, so that the column it applies to is constrained.
func constrainsWidth(box boxes.Box) bool {
	length := box.Base().Style.Width()
	return !indefiniteIntrinsicLength(length)
}

// columnGroupWidth returns the min-content or max-content width of a column
// group, which is the width set in the style or zero.
func columnGroupWidth(box boxes.Box, outer bool) float64 {
	width := 0.0
	if length := box.Base().Style.Width(); !indefiniteIntrinsicLength(length) {
		width = length.Dimension.Value
	}
	return adjustIntrinsicWidth(box, outer, width, true, true)
}

// tableCellMinMaxContentWidths returns the min-content and max-content widths
// of a cell (css-tables-3 §3.2). The min-content width ignores the width of
// the cell, which only raises the max-content width.
func tableCellMinMaxContentWidths(ctx *Context, cell *boxes.TableCellBox, outer bool) (minimum, maximum float64) {
	minimum = tableCellMinContentWidth(ctx, cell, outer)
	maximum = max(minimum, blockContentWidth(ctx, cell, outer, false))
	return minimum, maximum
}

// tableCellMinContentWidth returns the min-content width of a cell: the
// widest of its in-flow children, with the cell's own offsets.
func tableCellMinContentWidth(ctx *Context, cell *boxes.TableCellBox, outer bool) float64 {
	var widest float64
	for _, child := range boxes.ChildrenOf(cell) {
		if child.IsAbsolutelyPositioned() || child.IsNote() {
			continue
		}
		widest = firstMax(widest, minContentWidth(ctx, child, true))
	}
	return adjustIntrinsicWidth(cell, outer, widest, true, true)
}

// tableCellPreferredWidth returns the min-content or max-content width of a
// cell, as intrinsicContentWidth asks for it.
func tableCellPreferredWidth(ctx *Context, cell *boxes.TableCellBox, outer, minimum bool) float64 {
	low, high := tableCellMinMaxContentWidths(ctx, cell, outer)
	if minimum {
		return low
	}
	return high
}

// tableWrapperPreferredWidth returns the intrinsic width of a table wrapper
// that is not laid out yet.
func tableWrapperPreferredWidth(ctx *Context, wrapper boxes.Box, outer, minimum bool) float64 {
	widths := tableWidthsOf(ctx, wrapper)
	switch {
	case minimum && outer:
		return widths.outerMin
	case minimum:
		return widths.min
	case outer:
		return widths.outerMax
	default:
		return widths.max
	}
}

// wrappedTableOf returns the table wrapped by a table wrapper. When the wrapper
// wraps no table, the layout fails and nil is returned.
func wrappedTableOf(ctx *Context, wrapper boxes.Box) *boxes.TableBox {
	wrapped := boxes.GetWrappedTable(wrapper)
	if wrapped == nil {
		ctx.fail(fmt.Errorf("table wrapper of kind %s wraps no table", wrapper.Kind()))
		return nil
	}
	return wrapped.TableBase()
}

// tableWidthsOf returns the intrinsic widths of the table wrapped by a table
// wrapper. They are computed once per table and layout, since measuring a
// nested table depends on measuring the tables inside its cells.
func tableWidthsOf(ctx *Context, wrapper boxes.Box) tableWidths {
	table := wrappedTableOf(ctx, wrapper)
	if table == nil {
		return tableWidths{}
	}
	if widths, ok := ctx.tables[table]; ok {
		return widths
	}
	widths := computeTableWidths(ctx, wrapper, table)
	if ctx.tables == nil {
		ctx.tables = make(map[*boxes.TableBox]tableWidths)
	}
	ctx.tables[table] = widths
	return widths
}

// computeTableWidths computes the intrinsic widths of a table, its columns and
// the distribution of spacing (css-tables-3 §3 and §4, dbaron's intrinsic table
// algorithm).
func computeTableWidths(ctx *Context, wrapper boxes.Box, table *boxes.TableBox) tableWidths {
	grid, gridWidth := tableGridOf(table)
	gridHeight := len(grid)

	spacing := 0.0
	separated := table.Style.BorderCollapse() == "separate"
	if separated {
		spacing = float64(table.Style.BorderSpacing().X)
	}

	if gridWidth == 0 || gridHeight == 0 {
		// A table without cells is as wide as its own width or padding.
		return emptyTableWidths(ctx, wrapper, table)
	}

	// The column groups and columns that the grid has, by index.
	columnGroups := make([]boxes.Box, gridWidth)
	columns := make([]boxes.Box, gridWidth)
	index := 0
	for _, group := range table.ColumnGroups {
		for _, column := range group.Children {
			if index == gridWidth {
				break
			}
			columnGroups[index] = group
			columns[index] = column
			index++
		}
		if index == gridWidth {
			break
		}
	}

	// columnCells holds the cells of each column, from top to bottom.
	columnCells := make([][]*boxes.TableCellBox, gridWidth)
	for x := range gridWidth {
		for y := range gridHeight {
			columnCells[x] = append(columnCells[x], grid[y][x])
		}
	}

	minimums := make([]float64, gridWidth)
	maximums := make([]float64, gridWidth)
	percentages := make([]float64, gridWidth)
	var spanning []*boxes.TableCellBox
	spanCounts := map[int]bool{}

	// Intermediate widths for the columns that cells span only once.
	for i := range gridWidth {
		for _, box := range []boxes.Box{columnGroups[i], columns[i]} {
			if box == nil || isNilBox(box) {
				continue
			}
			var low, high float64
			if _, isGroup := box.(*boxes.TableColumnGroupBox); isGroup {
				low, high = columnGroupWidth(box, false), columnGroupWidth(box, false)
			} else {
				// Columns are sized like blocks, so box-sizing applies.
				column, ok := box.(boxes.Parent)
				if !ok {
					ctx.fail(fmt.Errorf("table column of kind %s has no children", box.Kind()))
					return tableWidths{}
				}
				low, high = blockContentWidth(ctx, column, true, true), blockContentWidth(ctx, column, true, false)
			}
			minimums[i] = firstMax(minimums[i], low)
			maximums[i] = firstMax(maximums[i], high)
			percentages[i] = firstMax(percentages[i], percentageContribution(box))
		}
		for _, cell := range columnCells[i] {
			if cell == nil {
				continue
			}
			if cell.ColSpan == 1 {
				low, high := tableCellMinMaxContentWidths(ctx, cell, true)
				minimums[i] = firstMax(minimums[i], low)
				maximums[i] = firstMax(maximums[i], high)
				percentages[i] = firstMax(percentages[i], percentageContribution(cell))
			} else {
				spanning = append(spanning, cell)
				spanCounts[cell.ColSpan-1] = true
			}
		}
	}

	// Intermediate percentages for the cells that span several columns: a
	// column that has no percentage of its own takes the contribution of the
	// spanning cells that start in it.
	spans := spanningCellsBySize(grid)
	spanSizes := make([]int, 0, len(spanCounts))
	for span := range spanCounts {
		spanSizes = append(spanSizes, span)
	}
	slices.Sort(spanSizes)
	for _, span := range spanSizes {
		contributions := make([]float64, gridWidth)
		for i, percentage := range percentages {
			contributions[i] = percentage
		}
		for _, spanning := range spans[span] {
			share := newSpanPercentageShare(spanning.cell, percentages, maximums)
			for i := spanning.from; i < spanning.to; i++ {
				if percentages[i] == 0 {
					contributions[i] = firstMax(contributions[i], share.of(i, maximums))
				}
			}
		}
		percentages = contributions
	}

	// Constrained columns are those whose width is set to a length.
	constrained := make([]bool, gridWidth)
	for i := range gridWidth {
		if columnGroups[i] != nil && constrainsWidth(columnGroups[i]) {
			constrained[i] = true
			continue
		}
		if columns[i] != nil && constrainsWidth(columns[i]) {
			constrained[i] = true
			continue
		}
		for _, cell := range columnCells[i] {
			if cell != nil && cell.ColSpan == 1 && constrainsWidth(cell) {
				constrained[i] = true
				break
			}
		}
	}

	// The percentages of the columns add up to at most 100.
	capped := make([]float64, gridWidth)
	for i, percentage := range percentages {
		used := 0.0
		for _, earlier := range percentages[:i] {
			used += earlier
		}
		capped[i] = min(percentage, 100-used)
	}
	percentages = capped

	// Spanning cells widen the columns they cover when they need more room.
	for _, cell := range spanning {
		minContent := minContentWidth(ctx, cell, true)
		maxContent := maxContentWidth(ctx, cell, true)
		from, to := cell.GridX, cell.GridX+cell.ColSpan
		columnsMin := tableSum(minimums[from:to])
		columnsMax := tableSum(maximums[from:to])
		cellSpacing := 0.0
		if separated {
			cellSpacing = float64(cell.ColSpan-1) * spacing
		}
		if minContent > columnsMin+cellSpacing {
			excess := minContent - (columnsMin + cellSpacing)
			distributeExcessWidth(excess, minimums, maximums, constrained, percentages, from, to)
		}
		if maxContent > columnsMax+cellSpacing {
			excess := maxContent - (columnsMax + cellSpacing)
			distributeExcessWidth(excess, maximums, maximums, constrained, percentages, from, to)
		}
	}

	// The table is as wide as its columns, and a column with a percentage
	// is as wide as its share of the whole.
	totalSpacing := 0.0
	if separated {
		populated := 0
		for _, cells := range columnCells {
			for _, cell := range cells {
				if cell != nil {
					populated++
					break
				}
			}
		}
		totalSpacing = spacing * float64(1+populated)
	}
	var smallPercentages []float64
	largeNumerator := 0.0
	for i := range gridWidth {
		if percentages[i] != 0 {
			smallPercentages = append(smallPercentages, maximums[i]/(percentages[i]/100))
		} else {
			largeNumerator += maximums[i]
		}
	}
	largeDenominator := (100 - tableSum(percentages)) / 100
	var large float64
	switch {
	case largeDenominator != 0:
		large = largeNumerator / largeDenominator
	case largeNumerator != 0:
		// The large percentage contribution is infinite in this case
		// (dbaron's intrinsic table algorithm), which is kept finite here
		// so that it can be compared and added.
		large = math.MaxInt64
	}
	contentMin := totalSpacing + tableSum(minimums)
	contentMax := totalSpacing + tableMax(append([]float64{tableSum(maximums), large}, smallPercentages...))

	// A table with a width in pixels has both min-content and max-content
	// widths equal to it.
	tableMin, tableMax := contentMin, contentMax
	if width := table.Style.Width(); !indefiniteIntrinsicLength(width) {
		tableMin = width.Dimension.Value
		tableMax = width.Dimension.Value
	}
	contentMin = max(contentMin, adjustIntrinsicWidth(table, false, tableMin, true, true))
	contentMax = max(contentMax, adjustIntrinsicWidth(table, false, tableMax, true, true))

	return tableWidths{
		min:         contentMin,
		max:         contentMax,
		outerMin:    intrinsicMarginWidth(table, intrinsicMarginWidth(wrapper, contentMin, true, true), true, true),
		outerMax:    intrinsicMarginWidth(table, intrinsicMarginWidth(wrapper, contentMax, true, true), true, true),
		columnMin:   minimums,
		columnMax:   maximums,
		percentages: percentages,
		constrained: constrained,
		spacing:     totalSpacing,
		columnCells: columnCells,
	}
}

// emptyTableWidths returns the widths of a table without cells, which are
// the width or the padding of the table itself. The rows of the table are
// dropped, so that the table is measured and laid out without them.
func emptyTableWidths(ctx *Context, wrapper boxes.Box, table *boxes.TableBox) tableWidths {
	table.Children = nil
	width := blockContentWidth(ctx, table, false, true)
	outer := intrinsicMarginWidth(wrapper, blockContentWidth(ctx, table, true, true), true, true)
	return tableWidths{min: width, max: width, outerMin: outer, outerMax: outer}
}

// spanningCell is a cell that spans several columns, with the columns that
// give it their percentage: from the one where it starts to the one before
// where the next cell of its row starts, or to the end of the grid.
type spanningCell struct {
	cell     *boxes.TableCellBox
	from, to int
}

// spanningCellsBySize returns the cells that span several columns, by the
// number of columns they span less one, and from top to bottom within each.
func spanningCellsBySize(grid [][]*boxes.TableCellBox) map[int][]spanningCell {
	bySize := map[int][]spanningCell{}
	for _, row := range grid {
		var last *boxes.TableCellBox
		from := 0
		flush := func(to int) {
			if last != nil && last.ColSpan > 1 {
				bySize[last.ColSpan-1] = append(bySize[last.ColSpan-1], spanningCell{last, from, to})
			}
		}
		for x, cell := range row {
			if cell != nil {
				flush(x)
				last, from = cell, x
			}
		}
		flush(len(row))
	}
	return bySize
}

// spanPercentageShare is the percentage that a cell spanning several columns
// gives to the columns that have none of their own: what its percentage has
// over the percentages of the columns it spans, shared out in proportion to
// their max-content widths, or equally when those are all zero.
type spanPercentageShare struct {
	diff, othersSum, equal float64
}

func newSpanPercentageShare(cell *boxes.TableCellBox, percentages, maximums []float64) spanPercentageShare {
	from, to := cell.GridX, cell.GridX+cell.ColSpan
	var baseline float64
	for _, p := range percentages[from:to] {
		baseline += p
	}
	share := spanPercentageShare{diff: max(0, percentageContribution(cell)-baseline)}
	others := 0
	for j := from; j < to; j++ {
		if percentages[j] == 0 {
			others++
			share.othersSum += maximums[j]
		}
	}
	share.equal = 1 / float64(max(others, 1))
	return share
}

// of returns the percentage that the cell gives to column x.
func (s spanPercentageShare) of(x int, maximums []float64) float64 {
	if s.othersSum == 0 {
		return s.diff * s.equal
	}
	return s.diff * (maximums[x] / s.othersSum)
}

// distributeExcessWidth gives the excess width to the columns in [from, to),
// following the groups of the distribution algorithm in css-tables-3 §3.5:
// unconstrained fixed columns first, in proportion to their max-content
// width, then the rest.
func distributeExcessWidth(excess float64, widths, maximums []float64, constrained []bool, percentages []float64, from, to int) {
	// The first group takes the excess in proportion to the max-content widths.
	proportional := func(keep func(i int) bool) bool {
		var columns []int
		var sum float64
		for i := from; i < to; i++ {
			if keep(i) && maximums[i] > 0 {
				columns = append(columns, i)
				sum += maximums[i]
			}
		}
		if len(columns) == 0 {
			return false
		}
		ratio := excess / sum
		for _, i := range columns {
			widths[i] += maximums[i] * ratio
		}
		return true
	}
	if proportional(func(i int) bool { return !constrained[i] && percentages[i] == 0 }) {
		return
	}

	// The second group shares the excess equally.
	var plain []int
	for i := from; i < to; i++ {
		if !constrained[i] && percentages[i] == 0 {
			plain = append(plain, i)
		}
	}
	if len(plain) != 0 {
		for _, i := range plain {
			widths[i] += excess / float64(len(plain))
		}
		return
	}

	if proportional(func(i int) bool { return constrained[i] && percentages[i] == 0 }) {
		return
	}

	// The fourth group takes the excess in proportion to the percentages.
	var withPercentage []int
	var percentageSum float64
	for i := from; i < to; i++ {
		if percentages[i] > 0 && maximums[i] > 0 {
			withPercentage = append(withPercentage, i)
			percentageSum += percentages[i]
		}
	}
	if len(withPercentage) != 0 {
		ratio := excess / percentageSum
		for _, i := range withPercentage {
			widths[i] += percentages[i] * ratio
		}
		return
	}

	// The last group shares the excess equally among all the columns.
	if to > from {
		for i := from; i < to; i++ {
			widths[i] += excess / float64(to-from)
		}
	}
}

// autoTableLayout sets the width of a table with the automatic table layout
// and the widths of its columns (CSS 2.1 §17.5.2.2). cb is the containing
// block of the table wrapper. It reports false when the layout failed.
func autoTableLayout(ctx *Context, wrapper boxes.Box, cb containingBlock) bool {
	table := wrappedTableOf(ctx, wrapper)
	if table == nil {
		return false
	}
	widths := tableWidthsOf(ctx, wrapper)
	if ctx.err != nil {
		return false
	}

	margins := 0.0
	if !wrapper.Base().MarginLeft.Auto {
		margins += wrapper.Base().MarginLeft.V
	}
	if !wrapper.Base().MarginRight.Auto {
		margins += wrapper.Base().MarginRight.V
	}
	paddings := table.PaddingLeft + table.PaddingRight
	borders := table.BorderLeftWidth + table.BorderRightWidth
	available := cb.Width.V - margins - paddings - borders

	if table.Width.Auto {
		switch {
		case available <= widths.min:
			table.Width = units.F(widths.min)
		case available < widths.max:
			table.Width = units.F(available)
		default:
			table.Width = units.F(widths.max)
		}
	} else if table.Width.V < widths.min {
		table.Width = units.F(widths.min)
	}

	gridWidth := len(widths.columnCells)
	if gridWidth == 0 {
		table.ColumnWidths = nil
		return true
	}

	assignable := table.Width.V - widths.spacing
	minimumGuess := slices.Clone(widths.columnMin)
	minimumPercentageGuess := slices.Clone(widths.columnMin)
	minimumSpecifiedGuess := slices.Clone(widths.columnMin)
	maximumGuess := slices.Clone(widths.columnMax)
	// The guesses are ordered from the narrowest to the widest.
	guesses := [][]float64{minimumGuess, minimumPercentageGuess, minimumSpecifiedGuess, maximumGuess}
	for i := range gridWidth {
		if widths.percentages[i] != 0 {
			minimumPercentageGuess[i] = firstMax(widths.percentages[i]/100*assignable, widths.columnMin[i])
			minimumSpecifiedGuess[i] = minimumPercentageGuess[i]
			maximumGuess[i] = minimumPercentageGuess[i]
		} else if widths.constrained[i] {
			minimumSpecifiedGuess[i] = widths.columnMax[i]
		}
	}

	// The relative 1e-9 tolerance absorbs floating point rounding.
	const tolerance = 1e-9
	if assignable*(1+tolerance) < tableSum(maximumGuess) {
		lower := guesses[0]
		for _, guess := range guesses {
			if tableSum(guess) <= assignable*(1+tolerance) {
				lower = guess
			} else {
				break
			}
		}
		upper := guesses[len(guesses)-1]
		for i := len(guesses) - 1; i >= 0; i-- {
			if tableSum(guesses[i]) >= assignable*(1-tolerance) {
				upper = guesses[i]
			} else {
				break
			}
		}
		if slices.Equal(upper, lower) {
			table.ColumnWidths = slices.Clone(upper)
		} else {
			added := make([]float64, gridWidth)
			for i := range added {
				added[i] = upper[i] - lower[i]
			}
			availableRatio := 0.0
			if sumAdded := tableSum(added); sumAdded != 0 {
				availableRatio = (assignable - tableSum(lower)) / sumAdded
			}
			table.ColumnWidths = make([]float64, gridWidth)
			for i := range table.ColumnWidths {
				table.ColumnWidths[i] = lower[i] + added[i]*availableRatio
			}
		}
		return true
	}

	table.ColumnWidths = maximumGuess
	excess := assignable - tableSum(maximumGuess)
	distributeExcessWidth(excess, table.ColumnWidths, widths.columnMax, widths.constrained,
		widths.percentages, 0, gridWidth)
	return true
}

// tableSum returns the sum of a list of widths.
func tableSum(values []float64) float64 {
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum
}

// tableMax returns the largest of a list of widths, or zero for an empty list.
func tableMax(values []float64) float64 {
	var largest float64
	for _, v := range values {
		largest = firstMax(largest, v)
	}
	return largest
}

// isNilBox reports whether a box interface holds a nil pointer.
func isNilBox(box boxes.Box) bool {
	switch b := box.(type) {
	case *boxes.TableColumnBox:
		return b == nil
	case *boxes.TableColumnGroupBox:
		return b == nil
	}
	return false
}
