// Package perfgolden is a regression oracle for changes that must not alter
// what pdfgen produces, such as optimizations of line breaking and layout.
//
// Its test renders a corpus of documents, each in three variants, and
// compares two things with the golden files in testdata/perfgolden: the
// SHA-256 of the PDF file and a dump of every laid-out line, with the
// position, width, text and glyph IDs of each of its text boxes. A change in
// the hash with no change in the dump points at drawing or writing; a
// change in the dump says which line moved.
//
// Run the oracle with
//
//	go test ./internal/perfgolden/
//
// and regenerate the golden files, when a change of the output is intended,
// with
//
//	PERFGOLDEN_UPDATE=1 go test ./internal/perfgolden/
package perfgolden
