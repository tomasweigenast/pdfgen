package pdfgen

// PDFVariant is a PDF standard that the file conforms to, the value of
// Options.PDFVariant. The zero value writes a plain PDF file.
type PDFVariant string

// The PDF variants. A variant sets the defaults of Options.PDFVersion and
// Options.OutputIntent, and the PDF/UA variants and the PDF/A variants of
// level A tag the content whatever Options.PDFTags says.
const (
	PDFA1B PDFVariant = "pdf/a-1b"
	PDFA2B PDFVariant = "pdf/a-2b"
	PDFA3B PDFVariant = "pdf/a-3b"
	PDFA2U PDFVariant = "pdf/a-2u"
	PDFA3U PDFVariant = "pdf/a-3u"
	PDFA4U PDFVariant = "pdf/a-4u"
	PDFA1A PDFVariant = "pdf/a-1a"
	PDFA2A PDFVariant = "pdf/a-2a"
	PDFA3A PDFVariant = "pdf/a-3a"
	PDFA4E PDFVariant = "pdf/a-4e"
	PDFA4F PDFVariant = "pdf/a-4f"
	PDFUA1 PDFVariant = "pdf/ua-1"
	PDFUA2 PDFVariant = "pdf/ua-2"
	PDFX1A PDFVariant = "pdf/x-1a"
	PDFX3  PDFVariant = "pdf/x-3"
	PDFX4  PDFVariant = "pdf/x-4"
	PDFX5G PDFVariant = "pdf/x-5g"
	// PDFDebug shows the named destinations of the pages as links named
	// after them.
	PDFDebug PDFVariant = "debug"
)

// OutputIntent is the output intent of a PDF file, the value of
// Options.OutputIntent: one of the constants, or the name of a color
// profile declared with @color-profile, such as OutputIntent("my-press").
type OutputIntent string

// The predefined output intents.
const (
	// OutputIntentSRGB is the sRGB color space.
	OutputIntentSRGB OutputIntent = "srgb"
	// OutputIntentDeviceCMYK is the DeviceCMYK color space, or the profile
	// declared with @color-profile device-cmyk.
	OutputIntentDeviceCMYK OutputIntent = "device-cmyk"
)

// AttachmentRelationship is the relationship between an attachment and the
// PDF file (ISO 32000-2 §7.11.3), the value of Attachment.Relationship and
// Options.AttachmentRelationships. Other values than the constants are
// written as given.
type AttachmentRelationship string

// The attachment relationships of ISO 32000-2.
const (
	RelationshipSource           AttachmentRelationship = "Source"
	RelationshipData             AttachmentRelationship = "Data"
	RelationshipAlternative      AttachmentRelationship = "Alternative"
	RelationshipSupplement       AttachmentRelationship = "Supplement"
	RelationshipEncryptedPayload AttachmentRelationship = "EncryptedPayload"
	RelationshipFormData         AttachmentRelationship = "FormData"
	RelationshipSchema           AttachmentRelationship = "Schema"
	RelationshipUnspecified      AttachmentRelationship = "Unspecified"
)

// LinkKind is the kind of a Link.
type LinkKind string

// The kinds of links.
const (
	// LinkExternal is a link to a URL.
	LinkExternal LinkKind = "external"
	// LinkInternal is a link to an anchor of the document.
	LinkInternal LinkKind = "internal"
	// LinkAttachment is a link to a file to attach to the document.
	LinkAttachment LinkKind = "attachment"
)

// BookmarkState is how an entry of the outline is shown when the document
// opens.
type BookmarkState string

// The states of the entries of the outline.
const (
	// BookmarkOpen shows the entries below the entry.
	BookmarkOpen BookmarkState = "open"
	// BookmarkClosed hides the entries below the entry.
	BookmarkClosed BookmarkState = "closed"
)

// stringsOf converts a slice of named strings to strings.
func stringsOf[S ~string](list []S) []string {
	if list == nil {
		return nil
	}
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = string(s)
	}
	return out
}
