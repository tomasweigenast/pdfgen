package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/tomasweigenast/pdfgen"
	// The command renders any document, so it carries the word lists that
	// break Thai, Lao, Khmer and Burmese text between words.
	_ "github.com/tomasweigenast/pdfgen/seadict"
)

// commit is set by the release build.
var commit = "unknown"

func main() {
	handleInterrupts()
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run executes the command and returns its exit status.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// Messages quote the URLs of the document; their passwords stay hidden.
	hidden := newRedactor(stderr)
	defer hidden.Flush()
	stderr = hidden

	cfg, err := parseArgs(args)
	var usage *usageError
	switch {
	case errors.As(err, &usage):
		fmt.Fprint(stderr, usageText())
		fmt.Fprintf(stderr, "pdfgen: error: %v\n", usage)
		return 2
	case err != nil:
		fmt.Fprintf(stderr, "pdfgen: %v\n", err)
		return 1
	}
	switch cfg.action {
	case kindHelp:
		fmt.Fprint(stdout, helpText())
		return 0
	case kindInfo:
		printInfo(stdout)
		return 0
	case kindVersion:
		fmt.Fprintf(stdout, "pdfgen %s (commit %s)\n", pdfgen.Version(), commit)
		return 0
	}

	defer setupLogging(cfg, stderr)()
	if err := convert(cfg, stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "pdfgen: %v\n", err)
		return 1
	}
	return 0
}

// buildOptions turns the command line into the options of the rendering,
// without the cache, the stylesheets and the attachments, which need files.
func buildOptions(cfg *config) pdfgen.Options {
	opts := pdfgen.Options{
		AttachmentRelationships: relationships(cfg.attachmentRelationships),
		PDFVariant:              pdfgen.PDFVariant(cfg.pdfVariant),
		PDFVersion:              cfg.pdfVersion,
		PDFForms:                cfg.pdfForms,
		PDFTags:                 cfg.pdfTags,
		UncompressedPDF:         cfg.uncompressedPDF,
		XMPMetadata:             cfg.xmpMetadata,
		CustomMetadata:          cfg.customMetadata,
		PresentationalHints:     cfg.presentationalHints,
		OutputIntent:            pdfgen.OutputIntent(cfg.outputIntent),
		OptimizeImages:          cfg.optimizeImages,
		FullFonts:               cfg.fullFonts,
		Hinting:                 cfg.hinting,
		Zoom:                    cfg.zoom,
		Shaper:                  pdfgen.Shaper(shaperOption(cfg.shaper)),
	}
	if cfg.pdfIdentifier != "" {
		opts.PDFIdentifier = []byte(cfg.pdfIdentifier)
	}
	if cfg.jpegQuality != nil {
		// Zero would leave the images alone; the lowest quality is 1.
		opts.JPEGQuality = max(*cfg.jpegQuality, 1)
	}
	if cfg.compressionLevel != nil {
		opts.CompressionLevel = *cfg.compressionLevel
	}
	if cfg.dpi != nil {
		opts.DPI = *cfg.dpi
	}
	return opts
}

// shaperOption maps the value of --shaper to Options.Shaper.
func shaperOption(v string) string {
	if v == "auto" {
		return string(pdfgen.ShaperAuto)
	}
	return v
}

// convert renders the input and writes the PDF file.
func convert(cfg *config, stdin io.Reader, stdout io.Writer) error {
	fetcher, err := newFetcher(cfg)
	if err != nil {
		return err
	}
	opts := buildOptions(cfg)
	if cfg.cacheFolder != "" {
		cache, err := pdfgen.NewDiskCache(cfg.cacheFolder)
		if err != nil {
			return fmt.Errorf("cache folder: %w", err)
		}
		// An interruption removes the files of the cache as well.
		forget := cleanups.add(func() { _ = cache.Close() })
		defer func() { forget(); _ = cache.Close() }()
		opts.Cache = cache
	}

	var sourceFetcher pdfgen.Fetcher = fetcher
	if cfg.timeoutSet && cfg.timeout <= 0 {
		sourceFetcher = noTimeFetcher{fetcher}
	}
	sourceOpts := []pdfgen.SourceOption{pdfgen.WithFetcher(sourceFetcher), pdfgen.WithMediaType(cfg.mediaType)}
	if cfg.encoding != "" {
		sourceOpts = append(sourceOpts, pdfgen.WithEncoding(cfg.encoding))
	}
	switch {
	case cfg.input != "-":
		switch {
		case cfg.baseURLSet && cfg.baseURL == "":
			// An empty base does not tell where the input is: references
			// resolve against the current directory.
			sourceOpts = append(sourceOpts, pdfgen.WithBaseURL("."))
		case cfg.baseURLSet:
			sourceOpts = append(sourceOpts, pdfgen.WithBaseURL(cfg.baseURL))
		}
	case !cfg.baseURLSet:
		sourceOpts = append(sourceOpts, pdfgen.WithBaseURL(".")) // the current directory
	case cfg.baseURL != "":
		sourceOpts = append(sourceOpts, pdfgen.WithBaseURL(cfg.baseURL))
	}

	var doc *pdfgen.HTML
	if cfg.input == "-" {
		doc, err = pdfgen.HTMLFromReader(stdin, sourceOpts...)
	} else {
		doc, err = pdfgen.HTMLGuess(cfg.input, sourceOpts...)
	}
	if err != nil {
		return err
	}

	// Stylesheets and attachments are read with the same fetcher and, for
	// stylesheets, the same media type as the document.
	for _, s := range cfg.stylesheets {
		css, err := pdfgen.CSSGuess(s, pdfgen.WithFetcher(fetcher), pdfgen.WithMediaType(cfg.mediaType))
		if err != nil {
			return fmt.Errorf("stylesheet %s: %w", s, err)
		}
		opts.Stylesheets = append(opts.Stylesheets, css)
	}
	for _, a := range cfg.attachments {
		opts.Attachments = append(opts.Attachments, pdfgen.AttachmentGuess(a, pdfgen.WithFetcher(fetcher)))
	}

	rendered, err := doc.Render(opts)
	if err != nil {
		return err
	}
	if cfg.output != "-" {
		return writeOutput(cfg.output, func(w io.Writer) error { return rendered.WritePDF(w, opts) })
	}
	// A failure must not leave a truncated file on the pipe.
	var buf bytes.Buffer
	if err := rendered.WritePDF(&buf, opts); err != nil {
		return err
	}
	if _, err := buf.WriteTo(stdout); err != nil {
		return fmt.Errorf("write PDF: %w", err)
	}
	return nil
}

// noTimeFetcher fails every network request: a timeout of zero or less leaves
// no time to make one. A timeout of one nanosecond would not do, since a
// coarse clock lets a fast local response arrive before it expires.
type noTimeFetcher struct{ *pdfgen.DefaultFetcher }

func (f noTimeFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error) {
	if i := strings.IndexByte(url, ':'); i > 0 {
		if s := strings.ToLower(url[:i]); s == "http" || s == "https" {
			err := fmt.Errorf("timeout: %w", context.DeadlineExceeded)
			if f.FailOnErrors {
				return nil, &pdfgen.FatalError{URL: url, Err: err}
			}
			return nil, &pdfgen.FetchError{URL: url, Err: err}
		}
	}
	return f.DefaultFetcher.Fetch(ctx, url, headers)
}

// newFetcher returns the fetcher that the URL options describe.
func newFetcher(cfg *config) (*pdfgen.DefaultFetcher, error) {
	f := pdfgen.NewDefaultFetcher()
	if cfg.timeoutSet {
		// Larger values would overflow the duration. The arithmetic is in
		// int64: an int may have 32 bits, and the constant would not fit.
		const maxSeconds = math.MaxInt64 / int64(time.Second)
		f.Timeout = time.Duration(min(int64(cfg.timeout), maxSeconds)) * time.Second
		if cfg.timeout <= 0 {
			// No time at all: requests fail at once. Zero or less would
			// mean no limit to the fetcher.
			f.Timeout = time.Nanosecond
		}
	}
	if cfg.allowedProtocolsSet {
		// A set: an empty list allows no protocol, and an empty name matches
		// nothing.
		f.AllowedProtocols = []string{}
		for _, p := range strings.Split(cfg.allowedProtocols, ",") {
			if p = strings.ToLower(strings.TrimSpace(p)); !slices.Contains(f.AllowedProtocols, p) {
				f.AllowedProtocols = append(f.AllowedProtocols, p)
			}
		}
	}
	if cfg.noHTTPRedirects {
		f.AllowRedirects = false
	}
	f.FailOnErrors = cfg.failOnHTTPErrors
	f.AllowPrivateNetworks = cfg.allowPrivate
	for _, h := range cfg.httpHeaders {
		if !strings.Contains(h, ":") {
			return nil, errors.New(`":" needed to separate HTTP header and value`)
		}
	}
	for _, h := range cfg.httpHeaders {
		name, value, _ := strings.Cut(h, ":")
		if f.Header == nil {
			f.Header = http.Header{}
		}
		f.Header.Set(name, value)
	}
	return f, nil
}

// relationships converts the values of --attachment-relationship.
func relationships(list []string) []pdfgen.AttachmentRelationship {
	var out []pdfgen.AttachmentRelationship
	for _, r := range list {
		out = append(out, pdfgen.AttachmentRelationship(r))
	}
	return out
}
