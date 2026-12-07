package pdfgen

import (
	"bufio"
	"fmt"
	"io"
	"os"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// Document is a laid-out document: its pages, ready to be written as a PDF
// file as many times as needed.
type Document struct {
	// Pages are the pages of the document, in order.
	Pages []*Page
	// Metadata is the information in the head of the HTML source.
	Metadata Metadata

	doc *pdf.Document
	// fetcher is the fetcher of the HTML source, which opens the files
	// named by the options when writing.
	fetcher Fetcher
}

// Page is a page of a Document.
type Page struct {
	// Width and Height are the size of the page in CSS pixels, with the
	// zoom of the PDF file not applied.
	Width, Height float64
}

// Metadata is the document information found in the head of an HTML
// document. Fields the document does not set are empty.
type Metadata struct {
	Title       string
	Description string
	Generator   string
	Lang        string
	Authors     []string
	Keywords    []string
	// Created and Modified are W3C date-time strings.
	Created  string
	Modified string
}

func newDocument(doc *pdf.Document) *Document {
	d := &Document{Pages: make([]*Page, len(doc.Pages)), Metadata: metadataOf(doc.Metadata), doc: doc}
	for i, p := range doc.Pages {
		d.Pages[i] = &Page{Width: p.Width, Height: p.Height}
	}
	return d
}

func metadataOf(m *html.Metadata) Metadata {
	if m == nil {
		return Metadata{}
	}
	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	return Metadata{
		Title:       deref(m.Title),
		Description: deref(m.Description),
		Generator:   deref(m.Generator),
		Lang:        deref(m.Lang),
		Authors:     m.Authors,
		Keywords:    m.Keywords,
		Created:     deref(m.Created),
		Modified:    deref(m.Modified),
	}
}

// WritePDF writes the document as a PDF file to w.
//
// A Document can be written by several goroutines at the same time, and
// each file is the same as when it is written alone. The writes take turns
// to draw the pages and embed their fonts and images, which use state that
// the document and its fonts keep, and run in parallel while they assemble
// and compress their files. Separate documents can be rendered and written
// concurrently, as long as they share no FontConfiguration with a rendering
// running at the same time.
func (d *Document) WritePDF(w io.Writer, opts Options) error {
	if err := opts.validateWrite(); err != nil {
		return err
	}
	logging.Progressf("Step 6 - Drawing pages and generating PDF")
	pdfOpts := pdf.Options{
		Zoom:         opts.Zoom,
		Uncompressed: opts.UncompressedPDF,
		PDFVersion:   opts.PDFVersion,
		Identifier:   opts.PDFIdentifier,

		Fetcher:                 d.fetcher,
		Attachments:             attachmentsOf(opts.Attachments),
		AttachmentRelationships: opts.AttachmentRelationships,
		Variant:                 opts.PDFVariant,
		Forms:                   opts.PDFForms,
		Tags:                    opts.PDFTags,
		XMPMetadata:             opts.XMPMetadata,
		CustomMetadata:          opts.CustomMetadata,
		OutputIntent:            opts.OutputIntent,
		FullFonts:               opts.FullFonts,
		Hinting:                 opts.Hinting,
	}
	if opts.Finisher != nil {
		pdfOpts.Finisher = func(p *writer.PDF) error { return opts.Finisher(d, p) }
	}
	err := d.doc.WritePDF(w, pdfOpts)
	if err != nil {
		return fmt.Errorf("write PDF: %w", err)
	}
	return nil
}

// WriteFile writes the document as a PDF file at path. A partial file is
// removed when writing fails.
func (d *Document) WriteFile(path string, opts Options) (err error) {
	if err := opts.validateWrite(); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create PDF file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	out := bufio.NewWriter(f)
	if err = d.WritePDF(out, opts); err == nil {
		err = out.Flush()
	}
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("close PDF file: %w", cerr)
	}
	return err
}
