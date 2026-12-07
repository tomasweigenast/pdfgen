package variants

import (
	"github.com/tomasweigenast/pdfgen/internal/html"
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
	// Identifier asks for a file identifier when none is given.
	Identifier bool
	// OutputIntent is the output intent the variant requires, used when
	// none is given.
	OutputIntent string
	// Tags tags the content, whatever the options say.
	Tags bool
}

// Context is what a variant knows of the document besides the file.
type Context struct {
	// Metadata is the metadata of the HTML source; it may be nil.
	Metadata *html.Metadata
	// XMP holds the XML fragments to add to the XMP metadata packet.
	XMP [][]byte
	// Attachments are the files embedded in the file, with their
	// relationships.
	Attachments []anchors.Attachment
	// Compress tells whether the streams of the file are compressed.
	Compress bool
}

// registry maps the names of the variants, as given in the options, to
// their definitions.
var registry = map[string]Variant{}

// Lookup returns the variant called name.
func Lookup(name string) (Variant, bool) {
	v, ok := registry[name]
	return v, ok
}

// OutputProfile is the ICC profile of an output intent: its name and the
// reference of its stream in the file.
type OutputProfile struct {
	Name    string
	Profile writer.Ref
}

// SetOutputIntent sets the output intent of catalog to profile, for the
// variant called variant, which chooses its subtype (ISO 32000-1 §14.11.5).
// A nil profile sets nothing.
//
// Output intents are not written yet: it sets nothing.
func SetOutputIntent(catalog *writer.Dict, variant string, profile *OutputProfile) {}
