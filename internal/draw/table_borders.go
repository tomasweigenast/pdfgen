package draw

import (
	"sort"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// collapsedSegment is one border of the grid of a table in the collapsing
// border model, as the line to stroke. Its width or height is zero, according
// to its side.
type collapsedSegment struct {
	border boxes.CollapsedBorder
	side   string
	rect   boxes.Rect
}

// drawCollapsedBorders paints the borders of a table whose cells share them
// (CSS 2.1 §17.6.2). Each border is a line centered on the edge of the cells,
// extended at both ends by half the widest border that meets it; stronger
// borders are painted last, on top.
func drawCollapsedBorders(s *stream.Stream, table *boxes.TableBox) {
	var rows []*boxes.TableRowBox
	for _, rg := range table.Children {
		for _, r := range boxes.ChildrenOf(rg) {
			rows = append(rows, r.(*boxes.TableRowBox))
		}
	}
	columnWidths := table.ColumnWidths
	// An empty table has nothing to draw.
	if len(rows) == 0 || len(columnWidths) == 0 || table.CollapsedBorderGrid == nil {
		return
	}

	gridHeight, gridWidth := len(rows), len(columnWidths)
	rowPositions := make([]float64, 0, gridHeight+1)
	for _, r := range rows {
		rowPositions = append(rowPositions, r.PositionY)
	}
	last := rows[gridHeight-1]
	rowPositions = append(rowPositions, last.PositionY+last.Height.V)
	columnPositions := append([]float64(nil), table.ColumnPositions...)
	columnPositions = append(columnPositions, columnPositions[len(columnPositions)-1]+columnWidths[gridWidth-1])
	verticalBorders, horizontalBorders := table.CollapsedBorderGrid.Vertical, table.CollapsedBorderGrid.Horizontal

	headerRows, footerRows := 0, 0
	if first, ok := table.Children[0].(*boxes.TableRowGroupBox); ok && first.IsHeader {
		headerRows = len(first.Children)
	}
	if lastGroup, ok := table.Children[len(table.Children)-1].(*boxes.TableRowGroupBox); ok && lastGroup.IsFooter {
		footerRows = len(lastGroup.Children)
	}
	bodyRowsOffset := 0
	if table.SkippedRows != 0 {
		bodyRowsOffset = table.SkippedRows - headerRows
	}
	footerRowsOffset := len(verticalBorders) - gridHeight

	// rowNumber maps a row of this fragment to its row in the whole table,
	// as the header and the footer are repeated on every page. For two
	// header rows, five body rows and three footer rows, the header is y < 2
	// for vertical borders and y < 3 for horizontal ones, and the footer is
	// y >= 7 for both.
	rowNumber := func(y int, horizontal bool) int {
		h := 0
		if horizontal {
			h = 1
		}
		switch {
		case headerRows != 0 && y < headerRows+h:
			return y
		case footerRows != 0 && y >= gridHeight-footerRows:
			return y + footerRowsOffset
		default:
			return y + bodyRowsOffset
		}
	}

	halfMaxWidth := func(grid [][]boxes.CollapsedBorder, yx [2][2]int, vertical bool) float64 {
		result := 0.
		for _, p := range yx {
			y, x := p[0], p[1]
			var inside bool
			if vertical {
				inside = 0 <= y && y < gridHeight && 0 <= x && x <= gridWidth
			} else {
				inside = 0 <= y && y <= gridHeight && 0 <= x && x < gridWidth
			}
			if inside {
				if w := grid[rowNumber(y, !vertical)][x].Width; w > result {
					result = w
				}
			}
		}
		return result / 2
	}

	var segments []collapsedSegment
	addVertical := func(x, y int) {
		b := verticalBorders[rowNumber(y, false)][x]
		if b.Width == 0 || b.Color.Alpha == 0 {
			return
		}
		posX := columnPositions[x]
		posY1 := rowPositions[y]
		if y != 0 || !table.SkipCellBorderTop {
			posY1 -= halfMaxWidth(horizontalBorders, [2][2]int{{y, x - 1}, {y, x}}, false)
		}
		posY2 := rowPositions[y+1]
		if y != gridHeight-1 || !table.SkipCellBorderBottom {
			posY2 += halfMaxWidth(horizontalBorders, [2][2]int{{y + 1, x - 1}, {y + 1, x}}, false)
		}
		segments = append(segments, collapsedSegment{b, "left", boxes.Rect{X: posX, Y: posY1, Height: posY2 - posY1}})
	}
	addHorizontal := func(x, y int) {
		if y == 0 && table.SkipCellBorderTop {
			return
		}
		if y == gridHeight && table.SkipCellBorderBottom {
			return
		}
		b := horizontalBorders[rowNumber(y, true)][x]
		if b.Width == 0 || b.Color.Alpha == 0 {
			return
		}
		posY := rowPositions[y]
		shiftBefore := halfMaxWidth(verticalBorders, [2][2]int{{y - 1, x}, {y, x}}, true)
		shiftAfter := halfMaxWidth(verticalBorders, [2][2]int{{y - 1, x + 1}, {y, x + 1}}, true)
		posX1 := columnPositions[x] - shiftBefore
		posX2 := columnPositions[x+1] + shiftAfter
		segments = append(segments, collapsedSegment{b, "top", boxes.Rect{X: posX1, Y: posY, Width: posX2 - posX1}})
	}

	for x := 0; x < gridWidth; x++ {
		addHorizontal(x, 0)
	}
	for y := 0; y < gridHeight; y++ {
		addVertical(0, y)
		for x := 0; x < gridWidth; x++ {
			addVertical(x+1, y)
			addHorizontal(x, y+1)
		}
	}

	// Bigger scores are painted last, on top.
	sort.SliceStable(segments, func(i, j int) bool {
		return lessBorderScore(segments[i].border.Score, segments[j].border.Score)
	})

	for _, seg := range segments {
		colors := styledColors(seg.border.Style, seg.border.Color.Color, seg.side)
		r := seg.rect
		s.Artifact(func() {
			s.PushState()
			drawLine(s, r.X, r.Y, r.X+r.Width, r.Y+r.Height, seg.border.Width, props.Keyword(seg.border.Style), colors, 0)
			s.PopState()
		})
	}
}

// lessBorderScore compares the scores of two borders: hidden first, then the
// width, then the style.
func lessBorderScore(a, b [3]float64) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}
