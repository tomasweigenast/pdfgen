// Package pdfwriter names the PDF objects that a finisher, set in
// pdfgen.Options.Finisher, can add to a PDF file before it is written.
//
// A PDF file under construction holds numbered objects. Add stores an
// object and returns a reference to it, which can then be placed in a
// dictionary or an array, such as the document catalog:
//
//	func(doc *pdfgen.Document, pdf *pdfwriter.PDF) error {
//		note := pdf.Add(pdfwriter.NewDict("Type", pdfwriter.Name("Note")))
//		pdf.Catalog().Set("Note", note)
//		return nil
//	}
//
// Every object added is written, in the order it was added, and dictionaries
// keep the order of their keys, so the same calls give the same file.
//
// NewDict panics on malformed arguments, such as a key that is not a name:
// they are mistakes of the program, not of its input.
package pdfwriter
