package main

import "github.com/tomasweigenast/pdfgen/internal/pdf/variants"

// The table below is the single description of the command line: the argument
// parser, the flag set, the usage line and the help text all read it.

type optionKind int

const (
	kindBool    optionKind = iota // takes no value
	kindString                    // takes a text value
	kindInt                       // takes an integer value
	kindFloat                     // takes a number
	kindChoice                    // takes one of a fixed set of values
	kindHelp                      // prints the help and stops
	kindInfo                      // prints the system information and stops
	kindVersion                   // prints the version and stops
)

// takesValue reports whether the option is followed by a value.
func (k optionKind) takesValue() bool {
	switch k {
	case kindString, kindInt, kindFloat, kindChoice:
		return true
	}
	return false
}

// Names of the groups of options, in the order the help shows them.
const (
	groupGeneral = ""
	groupRender  = "rendering options"
	groupHTML    = "HTML options"
	groupFetcher = "URL fetcher options"
	groupLogging = "command-line logging options"
)

var groupOrder = []string{groupGeneral, groupRender, groupHTML, groupFetcher, groupLogging}

// option describes one flag of the command line.
type option struct {
	short, long string
	kind        optionKind
	repeat      bool // may be given several times; the values add up
	group       string
	metavar     string // the name of the value in the usage and the help
	help        string
	choices     []string
	exclusive   bool // at most one option with this set may be given

	// A float option other than 0 must be at least minValue, and at most
	// maxValue when that is not 0. An int option with a maxValue must be
	// between minValue and maxValue.
	minValue, maxValue float64

	set func(c *config, value string)
}

// names returns the spelling of the option in error messages, such as
// "-q/--quiet".
func (o *option) names() string {
	if o.short == "" {
		return "--" + o.long
	}
	return "-" + o.short + "/--" + o.long
}

// pdfVariants are the values of --pdf-variant.
var pdfVariants = variants.Names()

// options lists every flag. The order matters: it is the order of the help,
// and of the candidates that an ambiguous abbreviation reports.
var options = []*option{
	{short: "h", long: "help", kind: kindHelp, group: groupGeneral,
		help: "show this help message and exit"},
	{short: "i", long: "info", kind: kindInfo, group: groupGeneral,
		help: "print information about the system and exit"},
	{long: "version", kind: kindVersion, group: groupGeneral,
		help: "print the version of pdfgen and exit"},

	{short: "s", long: "stylesheet", kind: kindString, repeat: true, group: groupRender,
		metavar: "STYLESHEET", help: "user stylesheet, a file path or a URL",
		set: func(c *config, v string) { c.stylesheets = append(c.stylesheets, v) }},
	{short: "a", long: "attachment", kind: kindString, repeat: true, group: groupRender,
		metavar: "ATTACHMENT", help: "file to embed in the PDF, a file path or a URL",
		set: func(c *config, v string) { c.attachments = append(c.attachments, v) }},
	{long: "attachment-relationship", kind: kindString, repeat: true, group: groupRender,
		metavar: "RELATIONSHIP", help: "how the next attachment relates to the document, such as Source or Data",
		set: func(c *config, v string) { c.attachmentRelationships = append(c.attachmentRelationships, v) }},
	{long: "pdf-identifier", kind: kindString, group: groupRender,
		metavar: "IDENTIFIER", help: "identifier of the PDF file",
		set: func(c *config, v string) { c.pdfIdentifier = v }},
	{long: "pdf-variant", kind: kindChoice, group: groupRender,
		metavar: "VARIANT", choices: pdfVariants, help: "PDF standard the file conforms to",
		set: func(c *config, v string) { c.pdfVariant = v }},
	{long: "pdf-version", kind: kindString, group: groupRender,
		metavar: "VERSION", help: "version of the PDF format, such as 1.7",
		set: func(c *config, v string) { c.pdfVersion = v }},
	{long: "pdf-forms", kind: kindBool, group: groupRender,
		help: "turn form controls into PDF form fields",
		set:  func(c *config, _ string) { c.pdfForms = true }},
	{long: "pdf-tags", kind: kindBool, group: groupRender,
		help: "tag the content of the PDF for accessibility",
		set:  func(c *config, _ string) { c.pdfTags = true }},
	{long: "uncompressed-pdf", kind: kindBool, group: groupRender,
		help: "write the PDF without compressing it, to ease debugging",
		set:  func(c *config, _ string) { c.uncompressedPDF = true }},
	{long: "compression-level", kind: kindInt, group: groupRender, minValue: 1, maxValue: 9,
		metavar: "N", help: "zlib level of the PDF streams, from 1 (fastest, largest file) to 9 (slowest, smallest, the default)",
		set: func(c *config, v string) { c.compressionLevel = intValue(v) }},
	{long: "xmp-metadata", kind: kindString, repeat: true, group: groupRender,
		metavar: "XMP", help: "XMP metadata file to embed in the PDF, a file path or a URL",
		set: func(c *config, v string) { c.xmpMetadata = append(c.xmpMetadata, v) }},
	{long: "custom-metadata", kind: kindBool, group: groupRender,
		help: "store the custom meta elements of the document in the PDF metadata",
		set:  func(c *config, _ string) { c.customMetadata = true }},
	{long: "output-intent", kind: kindString, group: groupRender,
		metavar: "INTENT", help: "color space of the output intent: srgb, device-cmyk or the name of a color profile",
		set: func(c *config, v string) { c.outputIntent = v }},
	{short: "p", long: "presentational-hints", kind: kindBool, group: groupRender,
		help: "turn presentational HTML attributes into styles",
		set:  func(c *config, _ string) { c.presentationalHints = true }},
	{long: "optimize-images", kind: kindBool, group: groupRender,
		help: "recompress images as tightly as possible without losing quality",
		set:  func(c *config, _ string) { c.optimizeImages = true }},
	{short: "j", long: "jpeg-quality", kind: kindInt, group: groupRender,
		metavar: "QUALITY", help: "recompress JPEG images at this quality, from 1 (worst) to 100 (best)",
		set: func(c *config, v string) { c.jpegQuality = intValue(v) }},
	{short: "D", long: "dpi", kind: kindInt, group: groupRender,
		metavar: "DPI", help: "highest resolution of the images in the PDF; larger ones are scaled down",
		set: func(c *config, v string) { c.dpi = intValue(v) }},
	{long: "full-fonts", kind: kindBool, group: groupRender,
		help: "embed whole font files instead of the glyphs the document uses",
		set:  func(c *config, _ string) { c.fullFonts = true }},
	{long: "hinting", kind: kindBool, group: groupRender,
		help: "keep the hinting instructions of embedded fonts",
		set:  func(c *config, _ string) { c.hinting = true }},
	{short: "c", long: "cache-folder", kind: kindString, group: groupRender,
		metavar: "FOLDER", help: "keep the cache in this folder instead of memory; created if needed, and the files it writes are removed at the end",
		set: func(c *config, v string) { c.cacheFolder = v }},
	{short: "z", long: "zoom", kind: kindFloat, group: groupRender, minValue: 0.001, maxValue: maxZoom,
		metavar: "FACTOR", help: "scale the pages of the PDF by this factor",
		set: func(c *config, v string) { c.zoom = floatValue(v) }},

	{long: "shaper", kind: kindChoice, group: groupRender,
		metavar: "SHAPER", choices: []string{"auto", "harfbuzz", "gotext"},
		help: "text shaping engine: auto uses harfbuzz when this build has it (it needs cgo) and gotext " +
			"otherwise; the PDF of builds with and without cgo may differ slightly",
		set: func(c *config, v string) { c.shaper = v }},

	{short: "e", long: "encoding", kind: kindString, group: groupHTML,
		metavar: "ENCODING", help: "character encoding of the input, overriding the one it declares",
		set: func(c *config, v string) { c.encoding = v }},
	{short: "m", long: "media-type", kind: kindString, group: groupHTML,
		metavar: "TYPE", help: "media type that media queries match, print by default",
		set: func(c *config, v string) { c.mediaType = v }},
	{short: "u", long: "base-url", kind: kindString, group: groupHTML,
		metavar: "URL", help: "URL that relative references of the input resolve against; by default the " +
			"location of the input, or the current directory for standard input; empty means none",
		set: func(c *config, v string) { c.baseURL, c.baseURLSet = v, true }},

	{short: "t", long: "timeout", kind: kindInt, group: groupFetcher,
		metavar: "SECONDS", help: "time limit of HTTP requests, in seconds",
		set: func(c *config, v string) { c.timeout, c.timeoutSet = *intValue(v), true }},
	{long: "allowed-protocols", kind: kindString, group: groupFetcher,
		metavar: "PROTOCOLS", help: "only fetch URLs of these protocols, a comma-separated list",
		set: func(c *config, v string) { c.allowedProtocols, c.allowedProtocolsSet = v, true }},
	{long: "no-http-redirects", kind: kindBool, group: groupFetcher,
		help: "do not follow HTTP redirects",
		set:  func(c *config, _ string) { c.noHTTPRedirects = true }},
	{long: "allow-private-networks", kind: kindBool, group: groupFetcher,
		help: "allow connections to loopback, private and link-local addresses, which are refused by default",
		set:  func(c *config, _ string) { c.allowPrivate = true }},
	{long: "block-private-networks", kind: kindBool, group: groupFetcher,
		help: "deprecated: private networks are blocked by default",
		set:  func(*config, string) {}},
	{long: "fail-on-http-errors", kind: kindBool, group: groupFetcher,
		help: "stop the rendering at the first HTTP error",
		set:  func(c *config, _ string) { c.failOnHTTPErrors = true }},
	{long: "http-header", kind: kindString, repeat: true, group: groupFetcher,
		metavar: "NAME:VALUE", help: "add this header to HTTP requests",
		set: func(c *config, v string) { c.httpHeaders = append(c.httpHeaders, v) }},

	{short: "v", long: "verbose", kind: kindBool, group: groupLogging, exclusive: true,
		help: "show warnings and the steps of the rendering",
		set:  func(c *config, _ string) { c.verbose = true }},
	{short: "d", long: "debug", kind: kindBool, group: groupLogging, exclusive: true,
		help: "show debugging messages too",
		set:  func(c *config, _ string) { c.debug = true }},
	{short: "q", long: "quiet", kind: kindBool, group: groupLogging, exclusive: true,
		help: "hide every message",
		set:  func(c *config, _ string) { c.quiet = true }},
}

// positionals are the arguments without a flag, in order.
var positionals = []struct{ name, help string }{
	{"input", "HTML file path or URL, or - for standard input"},
	{"output", "PDF file path, or - for standard output"},
}
