package variants

import (
	"log/slog"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// Variant is a PDF standard that a file can conform to, such as PDF/A-3b.
type Variant struct {
	// Apply makes the complete file conform: it is called once every page,
	// annotation, font and output intent has been added.
	Apply func(file *writer.PDF, ctx Context)
	Properties
}

// Properties are the options that a variant sets before the file is
// generated.
type Properties struct {
	// PDFVersion is the version the variant requires, used when none is
	// given.
	PDFVersion string
	// Identifier tells that the variant requires a file identifier, which
	// every file has.
	Identifier bool
	// OutputIntent is the output intent the variant requires, used when
	// none is given.
	OutputIntent string
	// Tags tags the content, whatever the options say.
	Tags bool
	// NoInterpolation writes images without the Interpolate flag, whatever
	// image-rendering says.
	NoInterpolation bool
	// NoTransparency tells the drawing that the standard forbids
	// transparency, so effects that need it are left out.
	NoTransparency bool
}

// Context is what a variant knows of the document besides the file.
type Context struct {
	// Logger receives the warnings of the writing; nil means
	// logging.Logger.
	Logger *slog.Logger
	// Metadata is the metadata of the HTML source; it may be nil.
	Metadata *html.Metadata
	// XMP holds the XML fragments to add to the XMP metadata packet.
	XMP [][]byte
	// Attachments are the files embedded in the file, with their
	// relationships.
	Attachments []anchors.Attachment
	// Compress tells whether the streams of the file are compressed.
	Compress bool
	// Pages are the pages of the file, in order.
	Pages []Page
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
}

// Page is a page of the file.
type Page struct {
	// Ref is the reference of the page dictionary.
	Ref writer.Ref
	// Anchors maps the anchor names of the page to their boxes (x1, y1, x2,
	// y2), in CSS pixels.
	Anchors map[string][4]float64
	// Matrix maps CSS pixels of the page to PDF user space.
	Matrix matrix.Matrix
}

func (c Context) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// names lists the variants in the order of the documentation.
var names []string

// registry maps the names of the variants, as given in the options, to
// their definitions.
var registry = map[string]Variant{}

func register(name string, v Variant) {
	names = append(names, name)
	registry[name] = v
}

func init() {
	registerPDFA()
	registerPDFUA()
	registerPDFX()
	register("debug", Variant{Apply: debug})
}

// Lookup returns the variant called name.
func Lookup(name string) (Variant, bool) {
	v, ok := registry[name]
	return v, ok
}

// Names returns the names of every variant: PDF/A, PDF/UA, PDF/X, then
// debug.
func Names() []string {
	return append([]string(nil), names...)
}
