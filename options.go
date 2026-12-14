package pdfgen

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/pdf/variants"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// Options configure the rendering of a document and the PDF file written
// from it. The zero value is valid and gives the defaults; for the boolean
// options this means that false cannot be told apart from an option left
// unset.
//
// Each field says when it applies: when the document is rendered (Render),
// when the PDF file is written (WritePDF and WriteFile of Document), or
// both. HTML.WritePDF and HTML.WriteFile do both with the same options.
type Options struct {
	// Stylesheets are applied after the stylesheets of the document, as user
	// styles. Render.
	Stylesheets []*CSS
	// Attachments are files embedded in the PDF file. Writing.
	Attachments []*Attachment
	// AttachmentRelationships are given, in order, to the attachments whose
	// Relationship is empty; the attachments left get "Unspecified".
	// Writing.
	AttachmentRelationships []string
	// PDFIdentifier is the first element of the file identifier. Empty
	// derives it from the content. Writing.
	PDFIdentifier []byte
	// PDFVariant is the PDF standard the file conforms to: one of
	// "pdf/a-1b", "pdf/a-2b", "pdf/a-3b", "pdf/a-2u", "pdf/a-3u",
	// "pdf/a-4u", "pdf/a-1a", "pdf/a-2a", "pdf/a-3a", "pdf/a-4e",
	// "pdf/a-4f", "pdf/ua-1", "pdf/ua-2", "pdf/x-1a", "pdf/x-3", "pdf/x-4"
	// and "pdf/x-5g", or "debug", which shows the named destinations of
	// the pages as links named after them. A variant sets the defaults of
	// PDFVersion and OutputIntent, and the PDF/UA variants and the PDF/A
	// variants of level A tag the content whatever PDFTags says. Render and
	// writing.
	PDFVariant string
	// PDFVersion is the version in the header of the file, such as "1.7".
	// Empty means 1.7, or the version that PDFVariant requires. Writing.
	PDFVersion string
	// PDFForms turns the form controls of the document into PDF form
	// fields. Render and writing.
	PDFForms bool
	// PDFTags tags the content of the PDF file for accessibility. Writing.
	PDFTags bool
	// UncompressedPDF writes streams and objects as they are, which makes the
	// file larger and easier to debug. Writing.
	UncompressedPDF bool
	// XMPMetadata are the paths or URLs of files holding XML fragments to
	// add to the XMP metadata packet of the PDF file, after those of
	// Document.Metadata.XMPMetadata. They are opened with the fetcher of
	// the document, and an error stops the writing. Only the variants of
	// PDFVariant write an XMP metadata packet. Writing.
	XMPMetadata []string
	// CustomMetadata stores the custom metadata of the HTML document, its
	// meta elements with other names, in the information dictionary of the
	// PDF file. The keys keep the ASCII letters and digits of the names;
	// names without any are skipped. Writing.
	CustomMetadata bool
	// PresentationalHints turns presentational HTML attributes, such as
	// width and bgcolor, into styles. Render.
	PresentationalHints bool
	// OutputIntent is the output intent of the PDF file: "srgb",
	// "device-cmyk" or the name of a color profile declared with
	// @color-profile. Empty chooses one from the color profiles of the
	// document, if any. Writing.
	OutputIntent string
	// OptimizeImages recompresses images as tightly as possible, without
	// losing quality. Render.
	OptimizeImages bool
	// JPEGQuality recompresses JPEG images at that quality, from 1 (worst)
	// to 100 (best); lower values mean 1 and higher values 100. Zero embeds
	// them unchanged. Render.
	JPEGQuality int
	// DPI is the highest resolution, in dots per inch of the printed page,
	// that images keep; larger ones are scaled down. Zero means no limit.
	// Render.
	DPI int
	// FullFonts embeds whole font files instead of the subsets of the glyphs
	// that the document uses. Writing.
	FullFonts bool
	// Hinting keeps the hinting instructions of the embedded TrueType
	// fonts, which make text crisper on screens of low resolution. Writing.
	Hinting bool
	// Cache keeps the images loaded by the rendering for other renderings
	// that share it. Nil gives the rendering a cache of its own. Render.
	Cache *Cache
	// Zoom scales the pages of the PDF file; zero means 1. It must be finite
	// and not negative. Writing.
	Zoom float64
	// Finisher, when not nil, post-processes the PDF file before it is
	// written. Writing.
	Finisher Finisher
	// FontConfig provides the fonts. Nil makes a new configuration for the
	// rendering. Render.
	FontConfig *FontConfiguration
	// CounterStyle holds the counter styles defined by @counter-style
	// rules, shared with other renderings. Nil gives the rendering its own.
	// Render.
	CounterStyle *CounterStyle
	// Shaper chooses the text shaping engine. ShaperAuto, the default, uses
	// HarfBuzz when this build includes it (it needs cgo) and GoText
	// otherwise; ShaperHarfBuzz fails in a build without cgo. The two give
	// the same layout in nearly every case, but the PDF files of builds with
	// and without cgo may differ slightly. Render.
	Shaper Shaper
	// Logger receives the warnings, errors and debugging messages of the
	// rendering, at the levels that its handler accepts, so that renderings
	// running at the same time can keep their messages apart. Nil sends them
	// to the logger set with SetLogger. The document keeps the logger of its
	// rendering for writing; a Logger given to the writing replaces it.
	// Render and writing.
	Logger *slog.Logger
}

// InputError is an invalid value in the options or the input of a
// function, such as an unknown PDF variant or shaper. Test for it with
// errors.As.
type InputError struct {
	// Option names the invalid option, such as "Shaper"; it may be empty.
	Option string
	// Message says what is wrong and what to do about it.
	Message string
}

func (e *InputError) Error() string { return e.Message }

// shaper returns the text shaper that the options choose. The error is an
// *InputError.
func (o *Options) shaper() (shape.Shaper, error) {
	s, err := linebreak.ResolveShaper(string(o.Shaper))
	if err != nil {
		return nil, &InputError{Option: "Shaper", Message: err.Error()}
	}
	return s, nil
}

// Shaper is a text shaping engine, the value of Options.Shaper.
type Shaper string

// The text shaping engines.
const (
	// ShaperAuto uses HarfBuzz when this build includes it, else GoText.
	ShaperAuto Shaper = linebreak.ShaperAuto
	// ShaperHarfBuzz shapes with HarfBuzz, which needs a build with cgo.
	ShaperHarfBuzz Shaper = linebreak.ShaperHarfBuzz
	// ShaperGoText shapes with the engine written in Go, in every build.
	ShaperGoText Shaper = linebreak.ShaperGoText
)

var pdfVersionPattern = regexp.MustCompile(`^[1-9]\.[0-9]$`)

// validateRender checks the options used when rendering.
func (o *Options) validateRender() error {
	if err := o.validateVariant(); err != nil {
		return err
	}
	if _, err := o.shaper(); err != nil {
		return err
	}
	if o.DPI < 0 {
		return fmt.Errorf("invalid DPI %d: must not be negative", o.DPI)
	}
	for _, css := range o.Stylesheets {
		if css == nil {
			return errors.New("nil stylesheet in options")
		}
	}
	return nil
}

// validateWrite checks the options used when writing the file.
func (o *Options) validateWrite() error {
	for _, a := range o.Attachments {
		if a == nil {
			return errors.New("nil attachment in options")
		}
	}

	if err := o.validateVariant(); err != nil {
		return err
	}
	if o.Zoom < 0 || math.IsNaN(o.Zoom) || math.IsInf(o.Zoom, 0) {
		return fmt.Errorf("invalid zoom %g: must be a finite number, not negative", o.Zoom)
	}
	if o.PDFVersion != "" && !pdfVersionPattern.MatchString(o.PDFVersion) {
		return fmt.Errorf("invalid PDF version %q: want a version such as 1.7", o.PDFVersion)
	}
	return nil
}

// validateVariant checks that PDFVariant names a variant, if any.
func (o *Options) validateVariant() error {
	if o.PDFVariant == "" {
		return nil
	}
	if _, ok := variants.Lookup(o.PDFVariant); !ok {
		return fmt.Errorf("invalid PDF variant %q: choose from %s", o.PDFVariant,
			strings.Join(variants.Names(), ", "))
	}
	return nil
}

// jpegQuality returns the JPEG quality to recompress images at: zero to keep
// them, otherwise the quality brought within 1 to 100.
func (o *Options) jpegQuality() int {
	if o.JPEGQuality == 0 {
		return 0
	}
	return min(max(o.JPEGQuality, 1), 100)
}
