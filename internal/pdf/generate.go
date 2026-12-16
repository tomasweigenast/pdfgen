package pdf

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/metadata"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/tags"
	"github.com/tomasweigenast/pdfgen/internal/pdf/variants"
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
	// CompressionLevel is the zlib level of the compressed streams, from 1
	// to 9; zero means the writer's default.
	CompressionLevel int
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
	// XMP holds XML fragments for the XMP metadata packet, which the
	// variants write.
	XMP [][]byte
	// XMPMetadata are the paths or URLs of files holding more fragments,
	// opened with Fetcher.
	XMPMetadata []string
	// Fetcher opens the XMPMetadata files and the attachments.
	Fetcher urls.Fetcher
	// CustomMetadata stores the custom metadata of the document in the
	// information dictionary.
	CustomMetadata bool
	// Attachments are files to embed.
	Attachments []Attachment
	// AttachmentRelationships are given, in order, to the attachments
	// without a relationship; the others get "Unspecified".
	AttachmentRelationships []string
	// Variant is the PDF standard the file conforms to, such as "pdf/a-3b".
	Variant string
	// Forms marks that the form controls were styled to be turned into PDF
	// form fields; the fields come from the controls whatever its value.
	Forms bool
	// Tags tags the content for accessibility.
	Tags bool
	// OutputIntent is "srgb", "device-cmyk" or the name of a color profile.
	OutputIntent string
	// Now returns the current time, used by the variants that date the
	// file; nil means time.Now.
	Now func() time.Time
	// Logger receives the warnings and errors of the writing; nil means
	// logging.Logger.
	Logger *slog.Logger
	// Cancel, when not nil, stops the writing once it is done, between
	// pages and before the file is written.
	Cancel context.Context
}

// canceled returns the error of opts.Cancel once it is done.
func (opts *Options) canceled() error {
	if opts.Cancel == nil {
		return nil
	}
	return opts.Cancel.Err()
}

// Attachment is a file to embed in the PDF file.
type Attachment = anchors.Attachment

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

	// The variant sets the options it requires before anything is drawn.
	var variant *variants.Variant
	if opts.Variant != "" {
		v, ok := variants.Lookup(opts.Variant)
		if !ok {
			return fmt.Errorf("unknown PDF variant %q", opts.Variant)
		}
		variant = &v
		if opts.PDFVersion == "" {
			opts.PDFVersion = v.PDFVersion
		}
		if opts.OutputIntent == "" {
			opts.OutputIntent = v.OutputIntent
		}
		opts.Tags = opts.Tags || v.Tags
	}

	// The XMP metadata files are read before the fonts are locked, as their
	// fetching may take time.
	// The XMP files are named by the caller, not by the document: they are
	// fetched without the restrictions of the document's sources.
	files, err := metadata.FetchXMP(urls.Unwrap(opts.Fetcher), opts.XMPMetadata)
	if err != nil {
		return err
	}
	xmp := append(slices.Clone(opts.XMP), files...)

	file := writer.New()
	// The font configurations are released even if drawing panics, so that a
	// caller that recovers can write the next document.
	err = func() error {
		fcs := doc.fontConfigurations()
		defer textfonts.LockAll(fcs)()
		for _, fc := range fcs {
			fc.SetLogger(opts.Logger)
		}
		defer func() {
			for _, fc := range fcs {
				fc.SetLogger(nil)
			}
		}()
		return paintDocument(file, doc, scale, compress, opts, variant, xmp)
	}()
	if err != nil {
		return err
	}

	if err := opts.canceled(); err != nil {
		return err
	}
	if opts.Finisher != nil {
		if err := opts.Finisher(file); err != nil {
			return fmt.Errorf("finisher: %w", err)
		}
	}

	// The errors of the writer name it; callers say what was written.
	return file.Write(w, writer.WriteOptions{
		Version:    opts.PDFVersion,
		Identifier: opts.Identifier,
		Compress:   compress,

		CompressionLevel: opts.CompressionLevel,
	})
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
// outlines, the metadata, and the fonts and images they use, then applies
// variant, if any. xmp holds the XMP metadata fragments of the options.
func paintDocument(file *writer.PDF, doc *Document, scale float64, compress bool, opts Options,
	variant *variants.Variant, xmp [][]byte) error {
	spaces, err := newColorSpaces(file, doc.ColorProfiles, opts.OutputIntent, compress)
	if err != nil {
		return err
	}
	resourcesRef := file.Reserve()
	res := stream.NewResources(spaces.dict)
	res.Logger = opts.Logger
	res.Fonts = fonts.NewRegistry(opts.FullFonts)
	res.Fonts.Logger = opts.Logger
	res.NoInterpolation = variant != nil && variant.NoInterpolation
	res.NoTransparency = variant != nil && variant.NoTransparency
	// Form fields can show any glyph of their fonts, which are embedded
	// whole from their first use, even by the text of an earlier page.
	for _, page := range doc.Pages {
		for _, face := range anchors.FormFaces(page.Forms) {
			res.Fonts.AddForForms(face)
		}
	}

	data := make([]*anchors.Data, len(doc.Pages))
	for i, page := range doc.Pages {
		data[i] = &page.Data
	}
	resolved := anchors.ResolveLinks(opts.Logger, data)

	var destinations []anchors.NamedDestination
	var tagged []tags.Page
	var pages []variants.Page
	linkedFiles := &anchors.LinkedFiles{Logger: opts.Logger}
	for i, page := range doc.Pages {
		if err := opts.canceled(); err != nil {
			return err
		}
		var marks *stream.Tags
		var links, widgets anchors.BoxAnnotations
		if opts.Tags {
			marks = &stream.Tags{}
			links, widgets = anchors.BoxAnnotations{}, anchors.BoxAnnotations{}
			tagged = append(tagged, tags.Page{Box: page.Box, Marks: marks, Links: links, Widgets: widgets})
		}
		s, dict, contents := newPage(file, page, res, resourcesRef, scale, compress, marks, spaces)
		if marks != nil {
			tags.SetPageEntries(dict, i)
		}
		m := pageMatrix(scale, page.Height)
		if annots := anchors.AddLinks(file, resolved[i].Links, m, links); len(annots) > 0 {
			dict.Set("Annots", annots)
		}
		ref := file.AddPage(dict)
		linkFetcher := opts.Fetcher
		if page.Fetcher != nil {
			linkFetcher = page.Fetcher
		}
		anchors.AddAnnotations(file, dict, resolved[i].Links, m, linkedFiles, linkFetcher, compress)
		anchors.AddForms(file, dict, ref, contents, page.Forms, m, resourcesRef, s, widgets)
		page.Paint(s, scale)
		if err := res.Fatal(); err != nil {
			return err
		}
		if err := file.Set(contents, s.Object()); err != nil {
			return err
		}
		destinations = append(destinations, anchors.Destinations(resolved[i].Destinations, ref, m)...)
		pages = append(pages, variants.Page{Ref: ref, Anchors: page.Anchors, Matrix: m})
	}
	anchors.AddOutlines(file, doc.BookmarkTree(scale, true), file.PageRefs())

	metadata.SetInfo(opts.Logger, file.Info(), file.Catalog(), doc.Metadata)
	if opts.CustomMetadata {
		metadata.SetCustomInfo(file.Info(), doc.Metadata)
	}

	var linked []html.Attachment
	if doc.Metadata != nil {
		linked = doc.Metadata.Attachments
	}
	attachments := anchors.EmbedFiles(file, linkedFiles, linked, opts.Attachments, opts.AttachmentRelationships,
		opts.Fetcher, compress)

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

	anchors.SetNameTree(file.Catalog(), destinations)

	if opts.Tags {
		tags.Add(opts.Logger, file, tagged, opts.PDFVersion)
	}

	// The output intent is chosen from the color profiles of the document.
	spaces.setOutputIntent(file.Catalog(), opts.Variant)

	if variant != nil {
		variant.Apply(file, variants.Context{
			Logger:      opts.Logger,
			Metadata:    doc.Metadata,
			XMP:         xmp,
			Attachments: attachments,
			Compress:    compress,
			Pages:       pages,
			Now:         opts.Now,
		})
	}
	return nil
}

// newPage returns the stream to draw page on, its page dictionary and the
// reference reserved for the stream, to be set once it is drawn. The
// MediaBox of the page is the bleed area, its TrimBox the page box and its
// BleedBox a margin of at most 10 points around the TrimBox. marks records
// the marked content of a tagged page; it is nil otherwise. spaces gives the
// color spaces of the page.
func newPage(file *writer.PDF, page *Page, res *stream.Resources, resourcesRef writer.Ref,
	scale float64, compress bool, marks *stream.Tags, spaces *colorSpaces) (*stream.Stream, *writer.Dict, writer.Ref) {
	bleed := page.Bleed
	left, top := -scale*bleed.Left, -scale*bleed.Top
	right := left + scale*(page.Width+bleed.Left+bleed.Right)
	bottom := top + scale*(page.Height+bleed.Top+bleed.Bottom)

	s := stream.New(res, stream.Options{
		PageRectangle: [4]float64{left / scale, top / scale, (right - left) / scale, (bottom - top) / scale},
		ColorSpace:    spaces.defaultSpace(),
		ColorProfiles: spaces.profileNames(),
		Compress:      compress,
		Tags:          marks,
		Logger:        res.Logger,
	})
	// The origin of the page is its top-left corner, with y going down.
	s.Transform(1, 0, 0, -1, 0, page.Height*scale)
	contents := file.Reserve()

	trimLeft, trimTop := left+scale*bleed.Left, top+scale*bleed.Top
	trimRight, trimBottom := right-scale*bleed.Right, bottom-scale*bleed.Bottom
	margin := func(width float64) float64 { return math.Min(maxBleedBox, scale*width) }

	dict := writer.NewDict(
		"Type", writer.Name("Page"),
		"MediaBox", box(left, top, right, bottom),
		"TrimBox", box(trimLeft, trimTop, trimRight, trimBottom),
		"BleedBox", box(
			trimLeft-margin(bleed.Left), trimTop-margin(bleed.Top),
			trimRight+margin(bleed.Right), trimBottom+margin(bleed.Bottom)),
		"Contents", contents,
		"Resources", resourcesRef,
	)
	return s, dict, contents
}

func box(left, top, right, bottom float64) writer.Array {
	return writer.Array{writer.Real(left), writer.Real(top), writer.Real(right), writer.Real(bottom)}
}
