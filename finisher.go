package pdfgen

import "github.com/tomasweigenast/pdfgen/pdfwriter"

// Finisher post-processes a PDF file before it is written: it is called
// with the document and the PDF file once every page, link, outline, font
// and image has been added, and can add objects or change the catalog and
// the information dictionary. An error stops the writing, and nothing is
// written.
type Finisher func(doc *Document, pdf *pdfwriter.PDF) error
