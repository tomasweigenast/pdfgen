package tags

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// SetPageEntries sets the entries that the page dictionary of a tagged page
// needs: the tab order following the structure and the key of the page,
// its index number, in the parent tree.
//
// Tagged PDF is not written yet: it sets nothing.
func SetPageEntries(page *writer.Dict, number int) {}

// Add builds the structure tree of file from the box trees of pages and the
// marked-content sequences that drawing them recorded in marks, one per
// page, and sets the catalog entries of tagged PDF. pdfVersion selects the
// PDF 2.0 standard structure namespace.
//
// Tagged PDF is not written yet: it adds nothing.
func Add(file *writer.PDF, pages []*boxes.PageBox, marks []*stream.Tags, pdfVersion string) {}
