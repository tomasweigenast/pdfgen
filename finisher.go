package pdfgen

import "github.com/tomasweigenast/pdfgen/pdfwriter"

// Finisher post-processes a PDF file before it is written: it is called
// with the document and the PDF file once every page, link, outline, font
// and image has been added, and can add objects or change the catalog and
// the information dictionary. An error stops the writing, and nothing is
// written.
//
// It is called once for each writing of a document, from the goroutine
// that writes it, with a PDF file of that writing: when a document is
// written by several goroutines at once, the finisher runs concurrently
// with distinct PDF files, so state it shares must be synchronized. The
// PDF file must not be kept or used once the finisher returns: pdfgen
// writes it then. No lock of the document or of its fonts is held while
// the finisher runs, so it may read the document and call its methods,
// such as BookmarkTree, but writing the same document again from the
// finisher with the same finisher recurses without end.
type Finisher func(doc *Document, pdf *pdfwriter.PDF) error
