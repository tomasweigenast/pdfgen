package layout_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/testutil/fuzzdoc"
)

// finiteGeometry returns a description of the first box below box whose
// position, size, margins, paddings or borders are not finite numbers.
func finiteGeometry(box boxes.Box) string {
	if ph, ok := box.(*boxes.AbsolutePlaceholder); ok && ph.Box != nil {
		box = ph.Box
	}
	b := box.Base()
	values := map[string]float64{
		"PositionX": b.PositionX, "PositionY": b.PositionY,
		"MarginTop": b.MarginTop.V, "MarginRight": b.MarginRight.V,
		"MarginBottom": b.MarginBottom.V, "MarginLeft": b.MarginLeft.V,
		"PaddingTop": b.PaddingTop, "PaddingRight": b.PaddingRight,
		"PaddingBottom": b.PaddingBottom, "PaddingLeft": b.PaddingLeft,
		"BorderTopWidth": b.BorderTopWidth, "BorderRightWidth": b.BorderRightWidth,
		"BorderBottomWidth": b.BorderBottomWidth, "BorderLeftWidth": b.BorderLeftWidth,
	}
	if !b.Width.Auto {
		values["Width"] = b.Width.V
	}
	if !b.Height.Auto {
		values["Height"] = b.Height.V
	}
	for name, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Sprintf("%v: %s = %v", box, name, v)
		}
	}
	for _, child := range boxes.AllChildren(box) {
		if msg := finiteGeometry(child); msg != "" {
			return msg
		}
	}
	return ""
}

// spacingOverflow returns how far the cells of a table may reach beyond it.
// The intrinsic width of a table that separates its columns by a spacing
// counts the spacing of the columns where a cell starts, and the layout
// places it between all the columns, so a cell that spans several columns
// reaches beyond the table by a spacing for each of the columns it covers but
// the first.
func spacingOverflow(t *boxes.TableBox) float64 {
	if t.Style.BorderCollapse() == "collapse" {
		return 0
	}
	spacing := math.Abs(float64(t.Style.BorderSpacing().X))
	overflow := 0.0
	for _, group := range t.Children {
		for _, row := range boxes.ChildrenOf(group) {
			for _, cell := range cellsOf(row) {
				overflow += float64(cell.ColSpan-1) * spacing
			}
		}
	}
	return overflow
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

// cellsInsideTables returns a description of the first table below box that
// has a cell outside its border box, horizontally. Rows of a table never
// reach beyond the cells, so the cells bound the content.
func cellsInsideTables(box boxes.Box) string {
	if ph, ok := box.(*boxes.AbsolutePlaceholder); ok && ph.Box != nil {
		box = ph.Box
	}
	if table, ok := box.(boxes.TableLike); ok {
		t := table.TableBase()
		const slack = 1e-3
		overflow := spacingOverflow(t)
		left := t.BorderBoxX()
		right := left + t.BorderWidth()
		scale := math.Max(1, math.Max(math.Abs(left), math.Abs(right)))
		for _, group := range t.Children {
			for _, row := range boxes.ChildrenOf(group) {
				for _, child := range boxes.ChildrenOf(row) {
					cell, ok := child.(*boxes.TableCellBox)
					if !ok {
						continue
					}
					x0 := cell.BorderBoxX()
					x1 := x0 + cell.BorderWidth()
					// The columns start at the right of a table that is
					// laid out from right to left, and overflow it on the
					// left.
					before, after := 0.0, overflow
					if t.Style.Direction() == "rtl" {
						before, after = overflow, 0
					}
					if x0 < left-before-slack*scale || x1 > right+after+slack*scale {
						return fmt.Sprintf("cell [%g, %g] outside table [%g, %g]", x0, x1, left, right)
					}
				}
			}
		}
	}
	for _, child := range boxes.AllChildren(box) {
		if msg := cellsInsideTables(child); msg != "" {
			return msg
		}
	}
	return ""
}

// fuzzAllocLimit is the memory that laying out one generated document may
// allocate. The documents are a few kilobytes, and ordinary ones take a few
// megabytes.
const fuzzAllocLimit = 512 << 20

// FuzzTableLayout lays out generated documents made of tables and checks that
// layout ends within a bounded amount of memory, that the geometry is finite and that the cells of a table stay
// inside it, whatever spans, widths, spacings and page sizes the document uses.
func FuzzTableLayout(f *testing.F) {
	seeds := []string{
		"",
		"\x00",
		strings.Repeat("\x03\x05", 80),
		strings.Repeat("\xff\x01\x07", 60),
		"table\x03\x01\x02\x04thead\x05tfoot\x06rowspan\x07colspan",
		"\x03\x09\x03\x09\x03\x09 caption \x03 border-collapse \x01\x08",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		skipSavedInputUnderRace(t)
		doc := fuzzdoc.Generate(data, fuzzdoc.Config{
			Features: fuzzdoc.Tables | fuzzdoc.FlowBlocks | fuzzdoc.PageRules,
			MaxNodes: 96,
			MaxSpan:  64,
		})
		// The emoji of the generator need a system font, whose file the
		// text layer reads again for every document and which would take
		// most of the memory budget below.
		doc = strings.ReplaceAll(doc, "😀", "x")
		var pages []*boxes.PageBox
		allocated := allocatedBy(func() { pages = boxtest.FakeHTML(t, doc).RenderPages(t) })
		if allocated > fuzzAllocLimit {
			t.Fatalf("layout allocated %d MiB\n%s", allocated>>20, doc)
		}
		for i, page := range pages {
			if msg := finiteGeometry(page); msg != "" {
				t.Fatalf("page %d: %s\n%s", i+1, msg, doc)
			}
			if msg := cellsInsideTables(page); msg != "" {
				t.Fatalf("page %d: %s\n%s", i+1, msg, doc)
			}
		}
	})
}
