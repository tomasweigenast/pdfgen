package tags

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// SetPageEntries sets the entries that the page dictionary of a tagged page
// needs: the tab order following the structure and the key of the page,
// its index number, in the parent tree (ISO 32000-1 §14.7.4.4).
func SetPageEntries(page *writer.Dict, number int) {
	page.Set("Tabs", writer.Name("S"))
	page.Set("StructParents", writer.Int(number))
}

// Add builds the structure tree of file from the box trees of pages and the
// marked-content sequences that drawing them recorded in marks, one per
// page, and sets the catalog entries of tagged PDF. pdfVersion selects the
// PDF 2.0 standard structure namespace.
//
// Tagged PDF is not written yet: it adds nothing.
func Add(file *writer.PDF, pages []*boxes.PageBox, marks []*stream.Tags, pdfVersion string) {}
