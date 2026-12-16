// Package pdfgen renders HTML and CSS documents to PDF.
//
// It implements the CSS 2.1 visual formatting model together with CSS Paged
// Media, Generated Content for Paged Media, Fragmentation, Flexbox, Grid and
// Multi-column layout, draws SVG images, and writes the result as PDF.
//
// # Rendering
//
// An [HTML] is loaded from a string, a file, a URL or a reader, and written
// with [HTML.WritePDF] or [HTML.WriteFile]:
//
//	doc, err := pdfgen.HTMLFromFile("invoice.html")
//	if err != nil {
//		return err
//	}
//	return doc.WriteFile("invoice.pdf", pdfgen.Options{})
//
// [HTML.Render] lays out the pages once and returns a [Document], which can be
// written several times, inspected through its pages, or combined with the
// pages of other documents with [Document.Copy].
//
// [Options] holds the options of the rendering and of the PDF file: user
// stylesheets, images, fonts, caches and the version of the file. A
// [Finisher] can change the PDF file before it is written, with the objects
// of package [github.com/tomasweigenast/pdfgen/pdfwriter].
//
// # PDF standards
//
// [Options.PDFVariant] writes files for PDF/A (archiving), PDF/UA
// (accessibility) and PDF/X (printing). [Options.PDFTags] tags the content
// for assistive technologies, [Options.PDFForms] turns HTML form controls
// into PDF form fields, and [Options.Attachments] embeds files, as
// <link rel=attachment> and <a rel=attachment> elements do. Color profiles
// declared with @color-profile are embedded, [Options.OutputIntent] chooses
// the output intent, and [Options.XMPMetadata] adds XML to the XMP metadata
// of the variants.
//
// # Resources
//
// Stylesheets, images and fonts are fetched by a [Fetcher]: a
// [DefaultFetcher] reads file:, http:, https: and data: URLs, and an
// application can provide its own with [WithFetcher]. Resources that cannot
// be loaded, like invalid CSS, are reported through the logger of the
// rendering, [Options.Logger], or the one set with [SetLogger], and
// skipped; only fatal errors, such as a [FatalError] returned by a fetcher,
// make the rendering fail.
//
// # Errors
//
// The errors of the package can be tested with errors.As and errors.Is
// against the exported types and values only: [InputError] for an invalid
// option or argument, [ErrUninitialized] for a value that was not made by
// the functions of the package, [FatalError], [FetchError] and [HTTPError]
// for fetching, and context.Canceled or context.DeadlineExceeded for a
// rendering or a writing stopped by its context. The errors of the system,
// such as an *fs.PathError, stay in the chain of the errors that wrap them.
// The text of the messages is not stable and may change in any version.
//
// # Concurrency
//
// Different documents can be rendered at the same time, an [HTML] can be
// rendered by several goroutines at once, and a [Document] can be written by
// several goroutines at once. A [Cache] can be shared by concurrent
// renderings; close it only once they have ended and their documents have
// been written. A [FontConfiguration] can be shared too, but the renderings
// and writings using it take turns. A [CounterStyle] must not be used by two
// renderings at the same time. A [Finisher] runs once per writing, and
// concurrently for concurrent writings.
//
// # Compatibility
//
// Write [Options] literals with field names: fields are added in new
// versions, and a new field defaults to its zero value, which keeps the
// behavior of the versions without it.
package pdfgen
