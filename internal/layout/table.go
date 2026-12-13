package layout

import (
	"errors"
	"math"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

var (
	errTableWithoutTable = errors.New("table wrapper without a table")
	errTableStructure    = errors.New("table row group without table rows")
	errSkipStack         = errors.New("invalid continuation of a table")
)

// tableWrapperWidth sets the column widths of the table of a wrapper and
// the width of the wrapper from them (CSS 2.1 §17.5.2). The fixed layout
// depends on the first row only; the automatic one is in table_auto.go.
func tableWrapperWidth(ctx *Context, wrapper boxes.Box, cb containingBlock) bool {
	table := boxes.GetWrappedTable(wrapper)
	if table == nil {
		ctx.fail(errTableWithoutTable)
		return false
	}
	t := table.TableBase()
	resolvePercentages(t, cb)
	if t.Style.TableLayout() == "fixed" && !t.Width.Auto {
		fixedTableLayout(t)
	} else if !autoTableLayout(ctx, wrapper, cb) {
		return false
	}
	wrapper.Base().Width = units.F(t.BorderWidth())
	return true
}

// fixedTableLayout sets the column widths of a table with a definite width
// from its columns and its first row (CSS 2.1 §17.5.2.1).
func fixedTableLayout(t *boxes.TableBox) {
	var columns []*boxes.TableColumnBox
	for _, group := range t.ColumnGroups {
		for _, child := range group.Children {
			if column, ok := child.(*boxes.TableColumnBox); ok {
				columns = append(columns, column)
			}
		}
	}
	var firstRowCells []*boxes.TableCellBox
	if len(t.Children) != 0 {
		if rows := boxes.ChildrenOf(t.Children[0]); len(rows) != 0 {
			firstRowCells = cellsOf(rows[0])
		}
	}
	// The grid is as wide as its columns, or as the first row needs.
	spanned := 0
	for _, cell := range firstRowCells {
		spanned += cell.ColSpan
	}
	numColumns := min(max(len(columns), spanned), maxTableColumns)

	// known tells which widths are set: a width is unknown until a column or
	// a cell that spans it gives one.
	widths := make([]float64, numColumns)
	known := make([]bool, numColumns)
	for i, column := range columns[:min(len(columns), numColumns)] {
		column.Width = resolveOnePercentage(column.Style, props.PropWidth, t.Width)
		if !column.Width.Auto {
			widths[i], known[i] = column.Width.V, true
		}
	}

	// Borders replace the spacing between the columns of a collapsing table.
	spacingX := 0.0
	if t.Style.BorderCollapse() != "collapse" {
		spacingX = float64(t.Style.BorderSpacing().X)
	}

	// A cell with a width sets the columns it spans that have no width yet.
	i := 0
	for _, cell := range firstRowCells {
		resolvePercentages(cell, containingBlockOf(t))
		if !cell.Width.Auto {
			width := cell.BorderWidth() - spacingX*float64(cell.ColSpan-1)
			var without []int
			for j := i; j < i+cell.ColSpan && j < numColumns; j++ {
				if known[j] {
					width -= widths[j]
				} else {
					without = append(without, j)
				}
			}
			if len(without) != 0 {
				perColumn := width / float64(len(without))
				for _, j := range without {
					widths[j], known[j] = perColumn, true
				}
			}
		}
		i += cell.ColSpan
	}

	// The remaining width is shared equally by the columns without a width.
	allSpacing := spacingX * float64(numColumns+1)
	minTableWidth := allSpacing
	var unknown []int
	for j := range widths {
		if known[j] {
			minTableWidth += widths[j]
		} else {
			unknown = append(unknown, j)
		}
	}
	if len(unknown) != 0 && t.Width.V >= minTableWidth {
		perColumn := (t.Width.V - minTableWidth) / float64(len(unknown))
		for _, j := range unknown {
			widths[j] = perColumn
		}
	} else {
		// The table is too narrow for its columns, so they get no width.
		for _, j := range unknown {
			widths[j] = 0
		}
	}

	// Extra width is shared equally by all columns. A negative extra widens
	// the table instead.
	sum := 0.0
	for _, w := range widths {
		sum += w
	}
	extra := t.Width.V - sum - allSpacing
	if extra <= 0 {
		t.Width = units.F(t.Width.V - extra)
	} else if numColumns != 0 {
		perColumn := extra / float64(numColumns)
		for j := range widths {
			widths[j] += perColumn
		}
	}
	t.ColumnWidths = widths
}

// cellsOf returns the cells of a row.
func cellsOf(row boxes.Box) []*boxes.TableCellBox {
	var cells []*boxes.TableCellBox
	for _, child := range boxes.ChildrenOf(row) {
		if cell, ok := child.(*boxes.TableCellBox); ok {
			cells = append(cells, cell)
		}
	}
	return cells
}

// rowGroupOf returns the row group that a box is, or nil for another box.
func rowGroupOf(box boxes.Box) *boxes.TableRowGroupBox {
	group, _ := box.(*boxes.TableRowGroupBox)
	return group
}

// cellBoxes returns the cells as boxes.
func cellBoxes(cells []*boxes.TableCellBox) []boxes.Box {
	out := make([]boxes.Box, len(cells))
	for i, cell := range cells {
		out[i] = cell
	}
	return out
}

// tableLayout lays out a table: its header and footer, the row groups and
// the rows that fit on the page, then its columns and column groups. Rows
// that do not fit move to the next page, where the table resumes. The
// result is a copy of the table with the laid-out children.
func tableLayout(ctx *Context, box boxes.Box, opts blockOptions) BlockResult {
	opts = opts.withDefaults()
	table, ok := box.(boxes.TableLike)
	if !ok {
		ctx.fail(errTableWithoutTable)
		return BlockResult{}
	}
	t := table.TableBase()

	var hasHeader, hasFooter bool
	if n := len(t.Children); n != 0 {
		if first := rowGroupOf(t.Children[0]); first != nil {
			hasHeader = first.IsHeader
		}
		if last := rowGroupOf(t.Children[n-1]); last != nil {
			hasFooter = last.IsFooter
		}
	}
	collapse := t.Style.BorderCollapse() == "collapse"
	removeStartDecoration := opts.SkipStack != nil && !hasHeader
	t.RemoveDecoration(removeStartDecoration, false)

	spacingX, spacingY := 0.0, 0.0
	if !collapse {
		spacing := t.Style.BorderSpacing()
		spacingX, spacingY = float64(spacing.X), float64(spacing.Y)
	}

	// Columns are placed from the left edge of the table, or from the right
	// one when the direction is rtl. The rows start at the left edge either way.
	rtl := t.Style.Direction() == "rtl"
	rowsLeftX := t.ContentBoxX() + spacingX
	var positions []float64
	var rowsWidth float64
	if !rtl {
		positionX := t.ContentBoxX()
		rowsX := positionX + spacingX
		for _, width := range t.ColumnWidths {
			positionX += spacingX
			positions = append(positions, positionX)
			positionX += width
		}
		rowsWidth = positionX - rowsX
	} else {
		positionX := t.ContentBoxX() + t.Width.V
		rowsX := positionX - spacingX
		for _, width := range t.ColumnWidths {
			positionX -= spacingX
			positionX -= width
			positions = append(positions, positionX)
		}
		rowsWidth = rowsX - positionX
	}
	t.ColumnPositions = positions

	// With collapsed borders, a table that starts on a later page takes the
	// border at the top of the row it starts with, which is the one drawn
	// for the table's top edge.
	skippedRows := 0
	if collapse {
		t.SkipCellBorderTop, t.SkipCellBorderBottom = false, false
		splitCells := false
		if len(opts.SkipStack) != 0 {
			skippedGroups, groupSkip, ok := onlyResume(opts.SkipStack)
			if !ok {
				ctx.fail(errSkipStack)
				return BlockResult{}
			}
			if len(groupSkip) != 0 {
				row, cellsSkip, _ := onlyResume(groupSkip)
				skippedRows = row
				splitCells = len(cellsSkip) != 0
			}
			for _, group := range t.Children[:min(skippedGroups, len(t.Children))] {
				skippedRows += len(boxes.ChildrenOf(group))
			}
		}
		if !splitCells && !hasHeader && t.CollapsedBorderGrid != nil {
			horizontal := t.CollapsedBorderGrid.Horizontal
			if skippedRows < len(horizontal) && len(horizontal[skippedRows]) != 0 {
				widest := 0.0
				for _, border := range horizontal[skippedRows] {
					widest = max(widest, border.Width)
				}
				t.BorderTopWidth = widest / 2
			}
		}
	}

	layouter := &tableLayouter{
		ctx:          ctx,
		table:        t,
		positioned:   opts.Positioned,
		collapse:     collapse,
		hasHeader:    hasHeader,
		hasFooter:    hasFooter,
		spacingX:     spacingX,
		spacingY:     spacingY,
		rowsLeftX:    rowsLeftX,
		rowsWidth:    rowsWidth,
		columnWidths: t.ColumnWidths,
		columnPos:    positions,
	}

	positionY := t.ContentBoxY()
	if opts.SkipStack == nil {
		positionY += spacingY
	}
	initialPositionY := positionY

	header, footer, body, positionY, resumeAt, nextPage, ok := layouter.allGroupsLayout(
		positionY, opts.BottomSpace, opts.PageIsEmpty, opts.SkipStack)
	if !ok {
		return BlockResult{NextPage: nextPage, AdjoiningMargins: &marginList{}}
	}

	children := make([]boxes.Box, 0, len(body)+2)
	if header != nil {
		children = append(children, header)
	}
	children = append(children, body...)
	if footer != nil {
		children = append(children, footer)
	}
	nt := table.CopyWithChildren(children).(boxes.TableLike).TableBase()
	nt.ColumnGroups = make([]*boxes.TableColumnGroupBox, len(t.ColumnGroups))
	for i, group := range t.ColumnGroups {
		nt.ColumnGroups[i] = group.DeepCopy().(*boxes.TableColumnGroupBox)
	}
	nt.RemoveDecoration(removeStartDecoration, resumeAt != nil && !hasFooter)
	if collapse {
		nt.SkippedRows = skippedRows
	}

	// A height larger than the rows adds space below the last row group.
	height := 0.0
	if !nt.Height.Auto {
		height = nt.Height.V
	}
	nt.Height = units.F(math.Max(height, positionY-nt.ContentBoxY()))

	// The last border spacing is below the rows, not below the columns.
	columnsHeight := positionY - initialPositionY
	if len(nt.Children) != 0 {
		columnsHeight -= spacingY
	}
	layouter.layoutColumns(nt, positions, initialPositionY, columnsHeight)

	if rtl {
		slices.Reverse(nt.ColumnWidths)
		slices.Reverse(nt.ColumnPositions)
	}

	if len(resumeAt) != 0 && !opts.PageIsEmpty && avoidPageBreak(nt.Style.BreakInside(), ctx) {
		ctx.removePlaceholders([]boxes.Box{nt}, opts.Positioned)
		return BlockResult{NextPage: nextPage, AdjoiningMargins: &marginList{}}
	}
	return BlockResult{
		Box:              nt,
		ResumeAt:         resumeAt,
		NextPage:         nextPage,
		AdjoiningMargins: &marginList{},
	}
}

// tableLayouter holds what the layout of the row groups of one table shares.
type tableLayouter struct {
	ctx          *Context
	table        *boxes.TableBox
	positioned   *positionedBoxes
	collapse     bool
	hasHeader    bool
	hasFooter    bool
	spacingX     float64
	spacingY     float64
	rowsLeftX    float64
	rowsWidth    float64
	columnWidths []float64
	columnPos    []float64
}

// allGroupsLayout lays out the header, the body and the footer of the
// table. The header and the footer are kept when the body still has room
// with them, and they are dropped when they do not fit on an empty page.
// ok is false when the table cannot be laid out on the page.
func (l *tableLayouter) allGroupsLayout(positionY, bottomSpace float64, pageIsEmpty bool, skipStack ResumeAt) (
	header, footer boxes.Box, body []boxes.Box, endY float64, resumeAt ResumeAt, nextPage PageBreak, ok bool,
) {
	t := l.table
	var headerGroup, footerGroup *boxes.TableRowGroupBox
	if l.hasHeader {
		headerGroup = rowGroupOf(t.Children[0])
	}
	if l.hasFooter {
		footerGroup = rowGroupOf(t.Children[len(t.Children)-1])
	}

	// The header and the footer only take room on a page that is not empty
	// when the page has no room for the table without them.
	headerFooterBottom := bottomSpace
	if !pageIsEmpty {
		headerFooterBottom = math.Inf(-1)
	}
	var headerHeight, footerHeight float64
	if headerGroup != nil {
		laid, resume, _ := l.groupLayout(headerGroup, positionY, headerFooterBottom, false, nil)
		if laid != nil && len(resume) == 0 {
			header = laid
			headerHeight = laid.Height.V + l.spacingY
		}
	}
	if footerGroup != nil {
		laid, resume, _ := l.groupLayout(footerGroup, positionY, headerFooterBottom, false, nil)
		if laid != nil && len(resume) == 0 {
			footer = laid
			footerHeight = laid.Height.V + l.spacingY
		}
	}

	// The body keeps its first group on the same page when the group avoids
	// breaks.
	skip := 0
	if index, _, ok := onlyResume(skipStack); ok {
		skip = index
	}
	avoidBreaks := false
	hasRows := false
	for _, group := range t.Children {
		g := rowGroupOf(group)
		if g == nil || g.IsHeader || g.IsFooter {
			continue
		}
		hasRows = true
	}
	for _, group := range t.Children[min(skip, len(t.Children)):] {
		if g := rowGroupOf(group); g != nil && !g.IsHeader && !g.IsFooter {
			avoidBreaks = avoidPageBreak(g.Style.BreakInside(), l.ctx)
			break
		}
	}

	// Each attempt keeps the header or the footer only when the body has
	// content with it, or when the table has no content at all.
	if header != nil && footer != nil {
		body, ok, resumeAt, nextPage, endY = l.bodyGroupsLayout(skipStack, positionY+headerHeight, bottomSpace+footerHeight, avoidBreaks)
		if len(body) != 0 || !hasRows || !pageIsEmpty {
			footer.Translate(0, endY-footer.Base().PositionY, false)
			endY += footerHeight
			return header, footer, body, endY, resumeAt, nextPage, ok
		}
		footer = nil
	}
	if header != nil && footer == nil {
		body, ok, resumeAt, nextPage, endY = l.bodyGroupsLayout(skipStack, positionY+headerHeight, bottomSpace, avoidBreaks)
		if len(body) != 0 || !hasRows || !pageIsEmpty {
			return header, nil, body, endY, resumeAt, nextPage, ok
		}
		header = nil
	}
	if footer != nil && header == nil {
		body, ok, resumeAt, nextPage, endY = l.bodyGroupsLayout(skipStack, positionY, bottomSpace+footerHeight, avoidBreaks)
		if len(body) != 0 || !hasRows || !pageIsEmpty {
			footer.Translate(0, endY-footer.Base().PositionY, false)
			endY += footerHeight
			return nil, footer, body, endY, resumeAt, nextPage, ok
		}
		footer = nil
	}
	body, ok, resumeAt, nextPage, endY = l.bodyGroupsLayout(skipStack, positionY, bottomSpace, pageIsEmpty)
	return header, footer, body, endY, resumeAt, nextPage, ok
}

// bodyGroupsLayout lays out the row groups of the body, from the one where
// the skip stack resumes. It reports whether the groups could be laid out,
// the position below them, and where the table resumes.
func (l *tableLayouter) bodyGroupsLayout(skipStack ResumeAt, positionY, bottomSpace float64, pageIsEmpty bool) (
	children []boxes.Box, ok bool, resumeAt ResumeAt, nextPage PageBreak, endY float64,
) {
	skip := 0
	if index, inner, found := onlyResume(skipStack); found {
		skip, skipStack = index, inner
	}
	nextPage = PageBreak{Break: "any"}
	ok = true
	originalPageIsEmpty := pageIsEmpty
	for i, child := range l.table.Children[min(skip, len(l.table.Children)):] {
		g := rowGroupOf(child)
		if g == nil || g.IsHeader || g.IsFooter {
			// Pages do not break before a header or after a footer.
			continue
		}
		indexGroup := i + skip
		g.Index = indexGroup

		if len(children) != 0 {
			pageBreak := blockLevelPageBreak(children[len(children)-1], g)
			if forcePageBreak(pageBreak, l.ctx) {
				nextPage.Break = string(pageBreak)
				resumeAt = ResumeAt{indexGroup: nil}
				break
			}
		}

		newGroup, resume, next := l.groupLayout(g, positionY, bottomSpace, pageIsEmpty, skipStack)
		skipStack = nil
		if newGroup == nil {
			var kept []boxes.Box
			kept, resumeAt = findEarlierRowBreak(l.ctx, g, indexGroup, children, originalPageIsEmpty, l.positioned)
			if resumeAt == nil {
				return nil, false, nil, next, positionY
			}
			children = kept
			nextPage = next
			break
		}
		children = append(children, newGroup)
		positionY += newGroup.Height.V + l.spacingY
		pageIsEmpty = false
		nextPage = next

		if len(resume) != 0 {
			resumeAt = ResumeAt{indexGroup: resume}
			break
		}
	}
	return children, ok, resumeAt, nextPage, positionY
}

// groupLayout lays out the rows of a row group that fit on the page, from
// the row where the skip stack resumes. It returns nil when the group cannot
// be laid out on this page, and then the group moves to the next one.
func (l *tableLayouter) groupLayout(group *boxes.TableRowGroupBox, positionY, bottomSpace float64, pageIsEmpty bool, skipStack ResumeAt) (
	*boxes.TableRowGroupBox, ResumeAt, PageBreak,
) {
	ctx := l.ctx
	table := l.table
	nextPage := PageBreak{Break: "any"}
	var resumeAt ResumeAt
	originalPageIsEmpty := pageIsEmpty

	resolvePercentages(group, containingBlockOf(table))
	group.PositionX = l.rowsLeftX
	group.PositionY = positionY
	group.Width = units.F(l.rowsWidth)

	isGroupStart := skipStack == nil
	skip := 0
	if !isGroupStart {
		index, inner, ok := onlyResume(skipStack)
		if !ok {
			ctx.fail(errSkipStack)
			return nil, nil, nextPage
		}
		skip, skipStack = index, inner
	}

	rows := boxes.ChildrenOf(group)
	// Cells that end on a row, by the number of rows that come before the
	// row where they end; rowspan makes a cell end on a later row.
	endingCellsByRow := make([][]*boxes.TableCellBox, len(rows))
	var newGroupChildren []boxes.Box
	for index := skip; index < len(rows); index++ {
		row, isRow := rows[index].(*boxes.TableRowBox)
		if !isRow {
			ctx.fail(errTableStructure)
			return nil, nil, nextPage
		}
		row.Index = index

		if len(newGroupChildren) != 0 {
			pageBreak := blockLevelPageBreak(newGroupChildren[len(newGroupChildren)-1], row)
			if forcePageBreak(pageBreak, ctx) {
				nextPage.Break = string(pageBreak)
				resumeAt = ResumeAt{index: nil}
				break
			}
		}

		resolvePercentages(row, containingBlockOf(table))
		row.PositionX = l.rowsLeftX
		row.PositionY = positionY
		row.Width = units.F(l.rowsWidth)

		cells := cellsOf(row)
		var newRowCells []*boxes.TableCellBox
		for indexCell, cell := range cells {
			// The grid may end before the cell does, and then the cell is
			// cut to the columns that exist.
			spanned := l.spannedWidths(cell.GridX, cell.ColSpan)
			cell.ColSpan = len(spanned)
			if cell.ColSpan == 0 {
				logging.Warnf(l.ctx.logger(), "This row has more columns than the table, ignored %d cells", len(cells)-indexCell)
				break
			}
			resolvePercentages(cell, containingBlockOf(table))
			if table.Style.Direction() == "rtl" {
				cell.PositionX = l.columnPos[cell.GridX+cell.ColSpan-1]
			} else {
				cell.PositionX = l.columnPos[cell.GridX]
			}
			cell.PositionY = row.PositionY
			cell.MarginTop = units.F(0)
			cell.MarginLeft = units.F(0)
			cell.Width = units.F(0)
			bordersAndPadding := cell.BorderWidth()
			sum := 0.0
			for _, w := range spanned {
				sum += w
			}
			cell.Width = units.F(sum + l.spacingX*float64(cell.ColSpan-1) - bordersAndPadding)

			var cellSkipStack ResumeAt
			if len(skipStack) != 0 {
				if inner, found := skipStack[indexCell]; found {
					cellSkipStack = inner
				} else {
					cellSkipStack = ResumeAt{len(boxes.ChildrenOf(cell)): nil}
				}
			}

			// With collapsed borders, a split cell lines up with the bottom
			// border of the header, or drops the top border of the table.
			if len(cellSkipStack) != 0 && l.collapse {
				if l.hasHeader {
					headerRows := boxes.ChildrenOf(table.Children[0])
					if len(headerRows) != 0 {
						if lastRow := cellsOf(headerRows[len(headerRows)-1]); len(lastRow) != 0 {
							var bottom float64
							for _, headerCell := range lastRow {
								bottom = max(bottom, headerCell.BorderBottomWidth)
							}
							cell.PositionY += bottom
						}
					}
				} else {
					table.SkipCellBorderTop = true
				}
			}

			// The content is laid out as if the page had something on it, so
			// that the cell can break. An empty page takes it anyway.
			// The content is laid out with height: auto, so that the cell grows
			// around its floats; the computed height is a minimum (CSS 2.1
			// §10.6.7 and §17.5.3). The copy of the style is kept on the new
			// cell, and the original cell gets its style back.
			cell.ComputedHeight = cell.Height
			cell.Height = units.Auto
			originalStyle := cell.Style
			if !originalStyle.Height().IsAutoSize() {
				styleCopy := originalStyle.Copy()
				styleCopy.Set(props.PropHeight, props.Length{Keyword: "auto"})
				cell.Style = styleCopy
			}
			newCell, cellResumeAt := cellFromLayout(blockContainerLayout(ctx, cell, table, blockOptions{
				BottomSpace: bottomSpace,
				SkipStack:   cellSkipStack,
				PageIsEmpty: pageIsEmpty,
				Positioned:  l.positioned,
			}))
			cell.Style = originalStyle
			if newCell == nil {
				empty := cell.CopyWithChildren(nil).(*boxes.TableCellBox)
				newCell, _ = cellFromLayout(blockContainerLayout(ctx, empty, table, blockOptions{
					BottomSpace: bottomSpace,
					SkipStack:   cellSkipStack,
					PageIsEmpty: true,
					Positioned:  &positionedBoxes{},
				}))
				if newCell == nil {
					newCell = empty
				}
				cellResumeAt = ResumeAt{0: nil}
			}

			newCell.RemoveDecoration(cellSkipStack != nil, false)
			if len(cellResumeAt) != 0 {
				if resumeAt == nil {
					resumeAt = ResumeAt{index: ResumeAt{}}
				}
				if resumeAt[index] == nil {
					resumeAt[index] = ResumeAt{}
				}
				resumeAt[index][indexCell] = cellResumeAt
			}
			newCell.Empty = true
			for _, child := range boxes.ChildrenOf(newCell) {
				if child.IsFloated() || child.IsInNormalFlow() {
					newCell.Empty = false
					break
				}
			}
			newCell.ContentHeight = newCell.Height.V
			if !newCell.ComputedHeight.Auto {
				newCell.Height = units.F(max(newCell.Height.V, newCell.ComputedHeight.V))
			}
			newRowCells = append(newRowCells, newCell)
		}

		// A row does not split when it, or one of its cells, avoids breaks.
		if len(resumeAt) != 0 && !pageIsEmpty {
			avoidBreak := avoidPageBreak(row.Style.BreakInside(), ctx)
			for _, cell := range cells {
				avoidBreak = avoidBreak || avoidPageBreak(cell.Style.BreakInside(), ctx)
			}
			if avoidBreak {
				ctx.removePlaceholders(cellBoxes(newRowCells), l.positioned)
				var kept []boxes.Box
				kept, resumeAt = findEarlierRowBreak(ctx, row, index, newGroupChildren, originalPageIsEmpty, l.positioned)
				if resumeAt == nil {
					return nil, nil, nextPage
				}
				newGroupChildren = kept
				break
			}
		}

		if len(resumeAt) != 0 {
			// A split row loses its bottom decoration.
			for _, cell := range newRowCells {
				cell.RemoveDecoration(false, true)
			}
		}
		newRow := row.CopyWithChildren(cellBoxes(newRowCells)).(*boxes.TableRowBox)

		// Cells aligned on the baseline share a baseline for the row. The
		// other cells are aligned at the top, the middle or the bottom.
		var baselineCells []*boxes.TableCellBox
		for _, cell := range newRowCells {
			switch align := cell.Style.VerticalAlign().Keyword; align {
			case "top", "middle", "bottom":
				cell.VerticalAlign = string(align)
			default:
				cell.VerticalAlign = "baseline"
				baseline := cellBaseline(cell)
				cell.Baseline = &baseline
				baselineCells = append(baselineCells, cell)
			}
		}
		if len(baselineCells) != 0 {
			rowBaseline := math.Inf(-1)
			for _, cell := range baselineCells {
				rowBaseline = max(rowBaseline, *cell.Baseline)
			}
			newRow.Baseline = &rowBaseline
			for _, cell := range baselineCells {
				extra := rowBaseline - *cell.Baseline
				if *cell.Baseline != rowBaseline && extra != 0 {
					addTopPadding(cell, extra)
				}
			}
		}

		// The row is as tall as its tallest cell that ends on it.
		for _, cell := range newRowCells {
			if i := cell.RowSpan - 1; i >= 0 && i < len(endingCellsByRow) {
				endingCellsByRow[i] = append(endingCellsByRow[i], cell)
			}
		}
		var endingCells []*boxes.TableCellBox
		if len(endingCellsByRow) != 0 {
			endingCells = endingCellsByRow[0]
			endingCellsByRow = endingCellsByRow[1:]
		}
		var rowBottomY float64
		if len(endingCells) != 0 {
			if newRow.Height.Auto {
				rowBottomY = math.Inf(-1)
				for _, cell := range endingCells {
					rowBottomY = max(rowBottomY, cell.PositionY+cell.BorderHeight())
				}
				newRow.Height = units.F(max(rowBottomY-newRow.PositionY, 0))
			} else {
				height := newRow.Height.V
				for _, cell := range endingCells {
					height = max(height, cell.BorderHeight())
				}
				newRow.Height = units.F(height)
				rowBottomY = newRow.PositionY + newRow.Height.V
			}
		} else {
			rowBottomY = newRow.PositionY
			newRow.Height = units.F(0)
		}
		if len(baselineCells) == 0 {
			newRow.Baseline = &rowBottomY
		}

		// Cells shorter than their row get the difference, as padding, so
		// that they are aligned as their vertical-align asks.
		for _, cell := range endingCells {
			cellBottomY := cell.PositionY + cell.BorderHeight()
			extra := rowBottomY - cellBottomY
			if extra != 0 {
				switch cell.VerticalAlign {
				case "bottom":
					addTopPadding(cell, extra)
				case "middle":
					extra /= 2
					addTopPadding(cell, extra)
					cell.PaddingBottom += extra
				default:
					cell.PaddingBottom += extra
				}
			}
			if !cell.ComputedHeight.Auto {
				shift := 0.0
				switch cell.VerticalAlign {
				case "middle":
					shift = (cell.ComputedHeight.V - cell.ContentHeight) / 2
				case "bottom":
					shift = cell.ComputedHeight.V - cell.ContentHeight
				}
				if shift > 0 {
					for _, child := range boxes.ChildrenOf(cell) {
						child.Translate(0, shift, false)
					}
				}
			}
		}

		nextPositionY := newRow.PositionY + newRow.Height.V
		if resumeAt == nil {
			nextPositionY += l.spacingY
		}

		// A split row that shows no cell at all moves to the next page as a
		// whole. Otherwise the split cells end the page with the row.
		breakCell := false
		if len(resumeAt) != 0 {
			allEmpty := true
			for _, cell := range newRowCells {
				allEmpty = allEmpty && cell.Empty
			}
			if allEmpty {
				nextPositionY = math.Inf(1)
				pageIsEmpty = false
				resumeAt = nil
			} else {
				breakCell = true
			}
		}

		// A row that overflows the page ends the group, unless the page has
		// nothing else on it.
		if !pageIsEmpty && ctx.OverflowsPage(bottomSpace, nextPositionY) {
			ctx.removePlaceholders(cellBoxes(newRowCells), l.positioned)
			var kept []boxes.Box
			kept, resumeAt = findEarlierRowBreak(ctx, row, index, newGroupChildren, originalPageIsEmpty, l.positioned)
			if resumeAt == nil {
				return nil, nil, nextPage
			}
			newGroupChildren = kept
			break
		}

		newGroupChildren = append(newGroupChildren, newRow)
		positionY = nextPositionY
		pageIsEmpty = false
		skipStack = nil

		if breakCell && l.collapse && !l.hasFooter {
			table.SkipCellBorderBottom = true
		}
		if breakCell || len(resumeAt) != 0 {
			break
		}
	}

	// A group that cannot keep its rows on the page, or avoids breaks,
	// moves to the next page as a whole.
	abort := len(resumeAt) != 0 && !originalPageIsEmpty &&
		(avoidPageBreak(group.Style.BreakInside(), ctx) || len(newGroupChildren) == 0)
	if abort {
		ctx.removePlaceholders(newGroupChildren, l.positioned)
		return nil, nil, nextPage
	}

	newGroup := group.CopyWithChildren(newGroupChildren).(*boxes.TableRowGroupBox)
	newGroup.RemoveDecoration(!isGroupStart, resumeAt != nil)

	// A row without a baseline takes the bottom of its cells, which rowspan
	// cells of the rows above may reach.
	for _, child := range boxes.ChildrenOf(newGroup) {
		row := child.Base()
		if row.Baseline != nil {
			continue
		}
		baseline := 0.0
		if cells := boxes.ChildrenOf(child); len(cells) != 0 {
			bottom := math.Inf(-1)
			for _, cell := range cells {
				bottom = max(bottom, cell.ContentBoxY()+cell.Base().Height.V)
			}
			baseline = bottom - row.PositionY
		}
		row.Baseline = &baseline
	}

	newGroup.Height = units.F(positionY - newGroup.PositionY)
	if len(newGroup.Children) != 0 {
		// The last border spacing is outside of the group.
		newGroup.Height = units.F(newGroup.Height.V - l.spacingY)
	}
	return newGroup, resumeAt, nextPage
}

// spannedWidths returns the widths of the grid columns that a cell spans.
func (l *tableLayouter) spannedWidths(gridX, colSpan int) []float64 {
	if gridX < 0 || gridX >= len(l.columnWidths) {
		return nil
	}
	end := min(gridX+colSpan, len(l.columnWidths))
	return l.columnWidths[gridX:end]
}

// layoutColumns sets the positions and sizes of the columns and of the
// column groups of the laid-out table.
func (l *tableLayouter) layoutColumns(table *boxes.TableBox, positions []float64, initialPositionY, columnsHeight float64) {
	for _, group := range table.ColumnGroups {
		for _, child := range group.Children {
			column, ok := child.(*boxes.TableColumnBox)
			if !ok {
				continue
			}
			resolvePercentages(column, containingBlockOf(table))
			if column.GridX < len(positions) {
				column.PositionX = positions[column.GridX]
				column.PositionY = initialPositionY
				column.Width = units.F(l.columnWidths[column.GridX])
				column.Height = units.F(columnsHeight)
			} else {
				// Columns beyond the grid are ignored.
				column.PositionX, column.PositionY = 0, 0
				column.Width, column.Height = units.F(0), units.F(0)
			}
			resolvePercentages(group, containingBlockOf(table))
			gridX := column.GridX
			column.GetCells = func() []*boxes.TableCellBox {
				var cells []*boxes.TableCellBox
				for _, rowGroup := range table.Children {
					for _, row := range boxes.ChildrenOf(rowGroup) {
						for _, cell := range cellsOf(row) {
							if cell.GridX == gridX {
								cells = append(cells, cell)
							}
						}
					}
				}
				return cells
			}
		}
		children := boxes.ChildrenOf(group)
		if len(children) == 0 {
			continue
		}
		first := children[0].Base()
		last := children[len(children)-1].Base()
		group.PositionX = first.PositionX
		group.PositionY = initialPositionY
		group.Width = units.F(last.PositionX + last.Width.V - first.PositionX)
		group.Height = units.F(columnsHeight)
	}
}

// findEarlierRowBreak looks for the place where the rows before element can
// end the page, when element does not fit there. It returns the rows that
// stay and where the rest resumes; the resume is nil when nothing can stay.
func findEarlierRowBreak(ctx *Context, element boxes.Box, index int, previous []boxes.Box, pageIsEmpty bool, positioned *positionedBoxes) ([]boxes.Box, ResumeAt) {
	if len(previous) != 0 {
		pageBreak := blockLevelPageBreak(previous[len(previous)-1], element)
		if avoidPageBreak(pageBreak, ctx) {
			if kept, resume, ok := findEarlierPageBreak(ctx, previous, positioned); ok {
				return kept, resume
			}
		} else {
			return previous, ResumeAt{index: nil}
		}
	}
	if pageIsEmpty {
		return previous, ResumeAt{index: nil}
	}
	return nil, nil
}

// cellFromLayout returns the cell that a block container layout produced,
// with where its content resumes. The cell is nil when nothing fits.
func cellFromLayout(result BlockResult) (*boxes.TableCellBox, ResumeAt) {
	cell, ok := result.Box.(*boxes.TableCellBox)
	if !ok {
		return nil, result.ResumeAt
	}
	return cell, result.ResumeAt
}

// addTopPadding increases the top padding of a box and moves its children
// down by the same amount.
func addTopPadding(box boxes.Box, extra float64) {
	box.Base().PaddingTop += extra
	for _, child := range boxes.ChildrenOf(box) {
		child.Translate(0, extra, false)
	}
}

// cellBaseline returns the y position of the baseline of a cell, measured
// from the top of its border box. Without an in-flow baseline, the baseline
// is the bottom of the content (CSS 2.1 §17.5.3).
func cellBaseline(cell *boxes.TableCellBox) float64 {
	if baseline := findBaseline(cell, false, true); baseline != nil {
		return *baseline - cell.PositionY
	}
	return cell.BorderTopWidth + cell.PaddingTop + cell.Height.V
}
