package pdf

import (
	"fmt"
	"io"
	"math"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/metadata"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// pointsPerPixel converts CSS pixels to PDF points: 72 points per inch over
// 96 pixels per inch.
const pointsPerPixel = 0.75

// maxBleedBox is the largest distance in points between the TrimBox and the
// BleedBox of a page.
const maxBleedBox = 10

// Options configure the PDF file. The zero value is valid.
type Options struct {
	// Zoom scales every length of the pages; zero means 1.
	Zoom float64
	// Uncompressed writes streams and objects as they are, for debugging.
	Uncompressed bool
	// PDFVersion is the version of the file header, such as "1.7"; empty
	// means 1.7.
	PDFVersion string
	// Identifier is the first element of the file identifier; empty derives
	// it from the content.
	Identifier []byte
	// FullFonts embeds whole font files instead of subsets.
	FullFonts bool
	// Hinting keeps the hinting instructions of subset TrueType fonts.
	Hinting bool
	// Finisher, when not nil, is called with the complete file before it is
	// written; its error stops the writing.
	Finisher func(*writer.PDF) error

	// The options below are not written yet: the public API rejects them
	// until they are.

	// Attachments are files to embed.
	Attachments []Attachment
	// AttachmentRelationships are given, in order, to the attachments
	// without a relationship; the others get "Unspecified".
	AttachmentRelationships []string
	// Variant is the PDF standard the file conforms to, such as "pdf/a-3b".
	Variant string
	// Forms turns form controls into PDF form fields.
	Forms bool
	// Tags tags the content for accessibility.
	Tags bool
	// XMPMetadata are the paths or URLs of XMP metadata files, opened with
	// Fetcher.
	XMPMetadata []string
	// Fetcher opens the XMPMetadata files.
	Fetcher urls.Fetcher
	// CustomMetadata stores the custom metadata of the document in the
	// information dictionary.
	CustomMetadata bool
	// OutputIntent is "srgb", "device-cmyk" or the name of a color profile.
	OutputIntent string
}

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
	// next of Options.AttachmentRelationships.
	Relationship string
}

// WritePDF writes the document as a PDF file to w.
func (d *Document) WritePDF(w io.Writer, opts Options) error {
	return Generate(d, w, opts)
}

// Generate writes doc as a PDF file to w.
//
// Several goroutines can write the same document at the same time: the pages
// are drawn and their fonts and images embedded with the font configurations
// of the document locked, and the file is assembled and compressed without.
func Generate(doc *Document, w io.Writer, opts Options) error {
	zoom := opts.Zoom
	if zoom == 0 {
		zoom = 1
	}
	scale := zoom * pointsPerPixel
	compress := !opts.Uncompressed

	file := writer.New()
	unlock := textfonts.LockAll(doc.fontConfigurations())
	err := paintDocument(file, doc, scale, compress, opts)
	unlock()
	if err != nil {
		return err
	}

	if opts.Finisher != nil {
		if err := opts.Finisher(file); err != nil {
			return fmt.Errorf("finisher: %w", err)
		}
	}

	err = file.Write(w, writer.WriteOptions{
		Version:    opts.PDFVersion,
		Identifier: opts.Identifier,
		Compress:   compress,
	})
	if err != nil {
		return fmt.Errorf("write PDF: %w", err)
	}
	return nil
}

// fontConfigurations returns the font configurations of the pages of d, with
// which they were laid out.
func (d *Document) fontConfigurations() []*textfonts.FontConfiguration {
	var fcs []*textfonts.FontConfiguration
	for _, page := range d.Pages {
		if page.Box == nil || page.Box.Style == nil {
			continue
		}
		if ctx := page.Box.Style.Context(); ctx != nil {
			fcs = append(fcs, ctx.FontConfig)
		}
	}
	return fcs
}

// paintDocument adds the pages of doc to file, with their links, the
// outlines, the metadata, and the fonts and images they use.
func paintDocument(file *writer.PDF, doc *Document, scale float64, compress bool, opts Options) error {
	colorSpaces := file.Add(stream.LabColorSpaces())
	resourcesRef := file.Reserve()
	res := stream.NewResources(colorSpaces)
	res.Fonts = fonts.NewRegistry(opts.FullFonts)

	data := make([]*anchors.Data, len(doc.Pages))
	for i, page := range doc.Pages {
		data[i] = &page.Data
	}
	resolved := anchors.ResolveLinks(data)

	var destinations []anchors.NamedDestination
	for i, page := range doc.Pages {
		dict := paintPage(file, page, res, resourcesRef, scale, compress)
		m := pageMatrix(scale, page.Height)
		if annots := anchors.AddLinks(file, resolved[i].Links, m); len(annots) > 0 {
			dict.Set("Annots", annots)
		}
		ref := file.AddPage(dict)
		destinations = append(destinations, anchors.Destinations(resolved[i].Destinations, ref, m)...)
	}
	anchors.AddOutlines(file, doc.BookmarkTree(scale, true), file.PageRefs())
	anchors.SetNameTree(file.Catalog(), destinations)
	metadata.SetInfo(file.Info(), file.Catalog(), doc.Metadata)

	fontDict, err := res.Fonts.Build(file, fonts.BuildOptions{
		Compress:   compress,
		Hinting:    opts.Hinting,
		PDFVersion: opts.PDFVersion,
	})
	if err != nil {
		return fmt.Errorf("embed fonts: %w", err)
	}
	res.Font = file.Add(fontDict)
	if err := res.Embed(file, resourcesRef); err != nil {
		return fmt.Errorf("embed resources: %w", err)
	}
	return nil
}

// paintPage draws page and returns its page dictionary, whose MediaBox is the
// bleed area, TrimBox the page box and BleedBox a margin of at most 10 points
// around the TrimBox.
func paintPage(file *writer.PDF, page *Page, res *stream.Resources, resourcesRef writer.Ref,
	scale float64, compress bool) *writer.Dict {
	bleed := page.Bleed
	left, top := -scale*bleed.Left, -scale*bleed.Top
	right := left + scale*(page.Width+bleed.Left+bleed.Right)
	bottom := top + scale*(page.Height+bleed.Top+bleed.Bottom)

	s := stream.New(res, stream.Options{
		PageRectangle: [4]float64{left / scale, top / scale, (right - left) / scale, (bottom - top) / scale},
		Compress:      compress,
	})
	// The origin of the page is its top-left corner, with y going down.
	s.Transform(1, 0, 0, -1, 0, page.Height*scale)
	page.Paint(s, scale)

	trimLeft, trimTop := left+scale*bleed.Left, top+scale*bleed.Top
	trimRight, trimBottom := right-scale*bleed.Right, bottom-scale*bleed.Bottom
	margin := func(width float64) float64 { return math.Min(maxBleedBox, scale*width) }

	return writer.NewDict(
		"Type", writer.Name("Page"),
		"MediaBox", box(left, top, right, bottom),
		"TrimBox", box(trimLeft, trimTop, trimRight, trimBottom),
		"BleedBox", box(
			trimLeft-margin(bleed.Left), trimTop-margin(bleed.Top),
			trimRight+margin(bleed.Right), trimBottom+margin(bleed.Bottom)),
		"Contents", file.Add(s.Object()),
		"Resources", resourcesRef,
	)
}

func box(left, top, right, bottom float64) writer.Array {
	return writer.Array{writer.Real(left), writer.Real(top), writer.Real(right), writer.Real(bottom)}
}
