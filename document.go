package pdfgen

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/urls"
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
	// budgeted is fetcher counting against the fetch limits of the
	// rendering, which writing shares with it. It is nil when the document
	// has no rendering to share them with.
	budgeted urls.Fetcher
	// logger is the logger of the rendering, which writing uses unless its
	// options give another.
	logger *slog.Logger
}

// Metadata is the document information found in the head of an HTML
// document. Fields the document does not set are empty.
type Metadata struct {
	// Title is the content of the title element.
	Title string
	// Description and Generator are the contents of the meta elements of
	// these names.
	Description string
	Generator   string
	// Lang is the lang attribute of the root element.
	Lang string
	// Authors holds the content of every author meta element, in order,
	// and Keywords the distinct keywords of the keywords meta elements,
	// which separate them with commas.
	Authors  []string
	Keywords []string
	// Created and Modified are W3C date-time strings.
	Created  string
	Modified string
	// Custom maps the names of the other meta elements, lower-cased, to the
	// content of the first element of each name.
	Custom map[string]string
	// XMPFragments holds XML fragments to add to the XMP metadata packet,
	// before those read from the files of Options.XMPMetadata. Rendering
	// leaves it empty. Unlike the other fields, which only describe the
	// source, it is read each time the document is written.
	XMPFragments [][]byte
	// XMPMetadata holds more XML fragments, added after those of
	// XMPFragments.
	//
	// Deprecated: Use XMPFragments, whose name does not clash with
	// Options.XMPMetadata, which lists files.
	XMPMetadata [][]byte
}

func newDocument(doc *pdf.Document) *Document {
	d := &Document{Pages: make([]*Page, len(doc.Pages)), Metadata: metadataOf(doc.Metadata), doc: doc}
	for i, p := range doc.Pages {
		d.Pages[i] = newPage(p)
	}
	return d
}

// Copy returns a document made of a subset of the pages of d, in the given
// order and with the metadata, options and fetcher of d. A nil pages means
// every page, while an empty one means none, which gives a valid PDF file
// without pages.
//
// The pages may come from other documents, which combines them in the
// document that Copy is called on:
//
//	var all []*pdfgen.Page
//	for _, doc := range documents {
//		all = append(all, doc.Pages...)
//	}
//	combined := documents[0].Copy(all)
//
// A page appears as many times as it is listed. Nil pages, and pages that
// were not obtained from the Pages of a document, are ignored.
//
// The copy writes with the fetcher and the logger of d for the files named
// by its options, but the files that a page links to as attachments are
// opened with the fetcher of the document that rendered the page. If the same
// URL is linked from pages of different documents it is opened once, by the
// first page that names it.
func (d *Document) Copy(pages []*Page) *Document {
	if d == nil {
		d = &Document{}
	}
	if pages == nil {
		pages = d.Pages
	}
	kept := make([]*Page, 0, len(pages))
	inner := make([]*pdf.Page, 0, len(pages))
	source := d.doc
	if source == nil {
		// A Document that did not come from a rendering has nothing to give
		// but its pages.
		source = &pdf.Document{}
	}
	for _, p := range pages {
		if p == nil || p.page == nil {
			continue
		}
		kept = append(kept, p)
		inner = append(inner, p.page)
	}
	return &Document{Pages: kept, Metadata: d.Metadata, doc: source.Copy(inner), fetcher: d.fetcher, budgeted: d.budgeted, logger: d.logger}
}

// BookmarkNode is an entry of the outline of a document.
type BookmarkNode struct {
	// Label is the text of the entry.
	Label string
	// Page is the index, from zero, of the page that holds the position
	// (X, Y) of the entry.
	Page int
	// X and Y are the position of the entry, as OutlineOptions say.
	X, Y float64
	// Children are the entries below this one.
	Children []BookmarkNode
	// State says how the entry is shown when the document opens.
	State BookmarkState
}

// OutlineOptions adjust the positions of the entries that Document.Outline
// returns. The zero value gives CSS pixels from the top-left corner of the
// page.
type OutlineOptions struct {
	// Scale multiplies the positions; zero means 1.
	Scale float64
	// PDFCoordinates puts the origin at the bottom-left corner of the page,
	// with Y growing upwards, as in the PDF user space.
	PDFCoordinates bool
}

// Outline returns the outline of the document: its bookmarks nested by
// level.
func (d *Document) Outline(opts OutlineOptions) []BookmarkNode {
	if d == nil || d.doc == nil {
		return nil
	}
	scale := opts.Scale
	if scale == 0 {
		scale = 1
	}
	return bookmarkNodes(d.doc.BookmarkTree(scale, opts.PDFCoordinates))
}

// BookmarkTree returns the outline of the document: its bookmarks nested
// by level. Positions are scaled by scale, where 0 means 1. They are in CSS
// pixels from the top-left corner of the page, unless transformPages is set:
// then the origin is the bottom-left corner of the page, as in the PDF user
// space.
//
// Deprecated: Use Outline, which takes these settings as OutlineOptions.
func (d *Document) BookmarkTree(scale float64, transformPages bool) []BookmarkNode {
	return d.Outline(OutlineOptions{Scale: scale, PDFCoordinates: transformPages})
}

func bookmarkNodes(nodes []pdf.BookmarkNode) []BookmarkNode {
	if len(nodes) == 0 {
		return nil
	}
	out := make([]BookmarkNode, len(nodes))
	for i, n := range nodes {
		out[i] = BookmarkNode{
			Label: n.Label, Page: n.Page, X: n.X, Y: n.Y,
			Children: bookmarkNodes(n.Children), State: BookmarkState(n.State),
		}
	}
	return out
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
		Custom:      maps.Clone(m.Custom),
	}
}

// WritePDF writes the document as a PDF file to w.
//
// A Document can be written by several goroutines at the same time, and
// each file is the same as when it is written alone. The writes take turns
// to draw the pages and embed their fonts and images, which use state that
// the document and its fonts keep, and run in parallel while they assemble
// and compress their files. Separate documents can be rendered and written
// concurrently; the renderings and writings that share a FontConfiguration
// take turns to use it.
//
// WritePDF is WritePDFContext with context.Background().
func (d *Document) WritePDF(w io.Writer, opts Options) error {
	return d.WritePDFContext(context.Background(), w, opts)
}

// WritePDFContext is WritePDF with a context. The attachments and the
// files of the options are fetched with ctx, and the writing stops once ctx
// is done, with an error for which errors.Is reports context.Canceled or
// context.DeadlineExceeded. Nothing is written to w then.
func (d *Document) WritePDFContext(ctx context.Context, w io.Writer, opts Options) error {
	return publicFatal(d.writePDFContext(ctx, w, opts))
}

func (d *Document) writePDFContext(ctx context.Context, w io.Writer, opts Options) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("write PDF: %w", err)
	}
	if d == nil || d.doc == nil {
		return errNoDocument
	}
	if w == nil {
		return &InputError{Message: "write PDF: nil writer"}
	}
	if err := opts.validateWrite(); err != nil {
		return err
	}
	logging.Progressf("Step 6 - Drawing pages and generating PDF")
	defer closeIdleFetcher(d.fetcher)
	writeFetcher := d.budgeted
	if writeFetcher == nil {
		writeFetcher = internalFetcher(d.fetcher)
	}
	pdfOpts := pdf.Options{
		Zoom:             opts.Zoom,
		Uncompressed:     opts.UncompressedPDF,
		CompressionLevel: opts.CompressionLevel,
		PDFVersion:       opts.PDFVersion,
		Identifier:       opts.PDFIdentifier,

		Fetcher:                 withContext(writeFetcher, ctx),
		Attachments:             attachmentsOf(ctx, opts.Attachments),
		AttachmentRelationships: stringsOf(opts.AttachmentRelationships),
		Variant:                 string(opts.PDFVariant),
		Forms:                   opts.PDFForms,
		Tags:                    opts.PDFTags,
		XMP:                     slices.Concat(d.Metadata.XMPFragments, d.Metadata.XMPMetadata),
		XMPMetadata:             opts.XMPMetadata,
		CustomMetadata:          opts.CustomMetadata,
		OutputIntent:            string(opts.OutputIntent),
		FullFonts:               opts.FullFonts,
		Hinting:                 opts.Hinting,
		Logger:                  opts.Logger,
		Cancel:                  ctx,
	}
	if pdfOpts.Logger == nil {
		pdfOpts.Logger = d.logger
	}
	if opts.Finisher != nil {
		pdfOpts.Finisher = func(p *writer.PDF) error { return opts.Finisher(d, p) }
	}
	if err := d.doc.WritePDF(w, pdfOpts); err != nil {
		return fmt.Errorf("write PDF: %w", err)
	}
	return nil
}

// errNoDocument is the error of writing a Document that is not the result of
// a rendering, such as the zero value.
var errNoDocument error = &uninitializedError{"write PDF: the document has no content: get it from HTML.Render or Document.Copy"}

// WriteFile writes the document as a PDF file at path. A partial file is
// removed when writing fails.
//
// WriteFile is WriteFileContext with context.Background().
func (d *Document) WriteFile(path string, opts Options) error {
	return d.WriteFileContext(context.Background(), path, opts)
}

// WriteFileContext is WriteFile with a context, which the writing uses as
// WritePDFContext does. No file is left at path when ctx is done before the
// writing ends.
func (d *Document) WriteFileContext(ctx context.Context, path string, opts Options) error {
	if d == nil || d.doc == nil {
		return errNoDocument
	}
	if err := opts.validateWrite(); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create PDF file: %w", err)
	}
	out := bufio.NewWriter(f)
	if err = d.WritePDFContext(ctx, out, opts); err == nil {
		err = out.Flush()
	}
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("close PDF file: %w", cerr)
	}
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}
