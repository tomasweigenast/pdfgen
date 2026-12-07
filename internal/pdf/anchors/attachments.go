package anchors

import (
	"time"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Attachment is a file to embed in the PDF file.
type Attachment struct {
	// Open opens the content of the file; the caller closes its body. The
	// base URL of the source names the file when Name is empty.
	Open func() (*urls.Source, error)
	// Name is the file name of the attachment.
	Name string
	// Description describes the attachment.
	Description string
	// Created and Modified are the dates of the file.
	Created, Modified time.Time
	// Relationship is the relationship with the PDF file; empty takes the
	// next of the relationships given with the attachments.
	Relationship string
}

// LinkedFiles remembers the files embedded for the attachment links of a
// document, so that a link split into several areas, or repeated on other
// pages, embeds its file once.
type LinkedFiles struct{}

// AddAnnotations adds to page a file attachment annotation for each link of
// kind attachment, embedding the linked file, fetched with fetcher, the
// first time files sees it. m maps CSS pixels of the page to PDF user space.
//
// File attachment annotations are not written yet: it adds nothing.
func AddAnnotations(file *writer.PDF, page *writer.Dict, links []Link, m matrix.Matrix,
	files *LinkedFiles, fetcher urls.Fetcher, compress bool) {
}

// EmbedFiles embeds the attachments of the document, linked by the head of
// the HTML source, followed by those of the options, in the EmbeddedFiles
// name tree of the catalog (ISO 32000-1 §7.11.4). The option attachments
// without a relationship take the next of relationships, then
// "Unspecified". It returns every attachment with its relationship, which
// the PDF/A variants record in the file specifications.
//
// Embedded files are not written yet: it adds nothing and returns nil.
func EmbedFiles(file *writer.PDF, linked []html.Attachment, attachments []Attachment,
	relationships []string, fetcher urls.Fetcher, compress bool) []Attachment {
	return nil
}
