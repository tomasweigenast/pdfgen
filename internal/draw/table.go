package draw

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// drawTable paints the backgrounds and borders of a table and its parts.
func drawTable(s *stream.Stream, t boxes.Box) {
	table := t.(boxes.TableLike).TableBase()
	collapse := table.Style.BorderCollapse() == "collapse"

	drawBackground(s, table.Background, true, nil, nil)
	for _, group := range table.ColumnGroups {
		drawBackground(s, group.Background, true, nil, nil)
		for _, column := range group.Children {
			drawBackground(s, column.Base().Background, true, nil, nil)
		}
	}
	for _, rg := range table.Children {
		drawBackground(s, rg.Base().Background, true, nil, nil)
		for _, r := range boxes.ChildrenOf(rg) {
			drawBackground(s, r.Base().Background, true, nil, nil)
			for _, c := range boxes.ChildrenOf(r) {
				cell := c.(*boxes.TableCellBox)
				if collapse || cell.Style.EmptyCells() == "show" || !cell.Empty {
					drawBackground(s, cell.Background, true, nil, nil)
				}
			}
		}
	}

	if collapse {
		drawCollapsedBorders(s, table)
		return
	}
	drawBorder(s, t)
	for _, rg := range table.Children {
		for _, r := range boxes.ChildrenOf(rg) {
			for _, c := range boxes.ChildrenOf(r) {
				cell := c.(*boxes.TableCellBox)
				if cell.Style.EmptyCells() == "show" || !cell.Empty {
					drawBorder(s, cell)
				}
			}
		}
	}
}
