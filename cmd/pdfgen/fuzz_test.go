package main

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/variants"
)

func FuzzParseArgs(f *testing.F) {
	for _, args := range [][]string{
		{"in.html", "out.pdf"},
		{"-pq", "-j10", "--no-http", "-", "-"},
		{"-s", "a.css", "--stylesheet=b.css", "-u", "", "--", "-", "-"},
		{"--pdf", "x", "-"},
		{"-z", "1e309", "-t", "-5", "--allowed-protocols", " HTTP, ,data", "-", "-"},
		{"--http-header", "a:b", "--http-header", "c", "-D", "-3", "in", "out"},
		{"-v", "-d", "-h"},
		{"--version", "--info"},
		// Repeated options: the last value wins, the lists add up.
		{"-j", "5", "-j", "7", "--pdf-identifier", "a", "--pdf-identifier=b", "-a", "x", "-a", "y", "i", "o"},
		{"-v", "-v", "--verbose", "i", "o"},
		// The separator and standard input and output.
		{"--", "-", "-"}, {"--", "--", "-"}, {"-", "--", "-"}, {"-u", "--", "-", "-"}, {"i", "o", "--", "-x"},
		// Empty values.
		{"-u", "", "-e", "", "-m", "", "--pdf-identifier=", "-c", "", "", ""}, {"", ""}, {"--=", "i", "o"},
		// Numbers at the edges.
		{"-z", "10000", "i", "o"}, {"-z", "10000.0000001", "i", "o"}, {"-z", "0.001", "i", "o"}, {"-z", "0.00099", "i", "o"},
		{"-z", "-0", "i", "o"}, {"-z", "0x1p3", "i", "o"}, {"-z", "1_0", "i", "o"}, {"-z", "1__0", "i", "o"},
		{"-z", "nan", "i", "o"}, {"-z", "-inf", "i", "o"}, {"-z", "1e-400", "i", "o"},
		{"-t", "9223372036854775807", "i", "o"}, {"-t", "9223372036854775808", "i", "o"}, {"-t", "0", "i", "o"},
		{"-j", "-9223372036854775808", "-D", "9223372036854775807", "i", "o"}, {"-j", " +1_0 ", "i", "o"},
		{"-j", "٣", "i", "o"}, {"-j10", "-D72", "-z2", "-t1", "i", "o"},
		// Groups of short options and attached values.
		{"-pvj", "5", "i", "o"}, {"-pqzq", "i", "o"}, {"-p=", "i", "o"}, {"-pé", "i", "o"}, {"-j\xff", "i", "o"},
		{"-qd", "i", "o"}, {"-vdq", "i", "o"},
		// Abbreviations.
		{"--no-http-red", "i", "o"}, {"--pdf-v", "i", "o"}, {"--pdf-var=pdf/a-3b", "i", "o"}, {"--h", "i", "o"},
		{"--stylesheet-", "i", "o"}, {"--zoom=2", "i", "o"}, {"--zo", "2", "i", "o"},
		// Words that look like options.
		{"-1", "-.5", "i", "o"}, {"-a b", "i", "o"}, {"-5", "o"}, {"-z", "-1", "i", "o"},
		{"--pdf-variant", "pdf/ua-1", "--pdf-version", "1.4", "i", "o"}, {"--pdf-version", "x", "i", "o"},
		{"--allowed-protocols", "", "i", "o"}, {"--allowed-protocols=,,", "i", "o"},
		{"--http-header", ":", "--http-header", "a:b:c", "--http-header", " : ", "i", "o"},
	} {
		f.Add(strings.Join(args, "\x00"))
	}
	f.Fuzz(func(t *testing.T, joined string) {
		args := strings.Split(joined, "\x00")
		cfg, err := parseArgs(args)
		var usage *usageError
		if err != nil {
			if !errors.As(err, &usage) {
				t.Fatalf("parse %q: error %v is not a usage error", args, err)
			}
			return
		}
		// The parser is a function of its arguments.
		if again, err := parseArgs(args); err != nil || !reflect.DeepEqual(cfg, again) {
			t.Fatalf("parse %q twice: %+v, %+v, %v", args, cfg, again, err)
		}
		if cfg.action != kindBool {
			return
		}
		checkAccepted(t, args, cfg)
	})
}

// checkAccepted checks what the rest of the command may rely on after the
// parser accepted a command line.
func checkAccepted(t *testing.T, args []string, cfg *config) {
	t.Helper()
	fail := func(format string, a ...any) {
		t.Helper()
		t.Fatalf("parse %q: "+format, append([]any{args}, a...)...)
	}

	// Both files are there; an empty name is a name like any other, which the
	// rendering reports.
	if !slices.Contains(args, cfg.input) || !slices.Contains(args, cfg.output) {
		fail("input %q or output %q is not an argument", cfg.input, cfg.output)
	}
	if cfg.verbose && cfg.debug || cfg.verbose && cfg.quiet || cfg.debug && cfg.quiet {
		fail("more than one of -v, -d and -q")
	}

	opts := buildOptions(cfg)
	// A negative zoom is accepted here and rejected when the rendering
	// validates its options, with the status of a failed conversion.
	if math.IsNaN(opts.Zoom) || math.IsInf(opts.Zoom, 0) || opts.Zoom > maxZoom {
		fail("zoom %v is not finite or exceeds the maximum", opts.Zoom)
	}
	if opts.Zoom != 0 && math.Abs(opts.Zoom) < 0.001 {
		fail("zoom %v is below the minimum", opts.Zoom)
	}
	if cfg.jpegQuality != nil && opts.JPEGQuality < 1 {
		fail("JPEG quality %d would leave the images alone", opts.JPEGQuality)
	}
	if cfg.jpegQuality == nil && opts.JPEGQuality != 0 {
		fail("JPEG quality %d without the option", opts.JPEGQuality)
	}
	if cfg.dpi == nil && opts.DPI != 0 || cfg.dpi != nil && opts.DPI != *cfg.dpi {
		fail("DPI %d does not follow the option", opts.DPI)
	}
	if opts.PDFVariant != "" {
		if _, ok := variants.Lookup(string(opts.PDFVariant)); !ok {
			fail("variant %q is not a variant", opts.PDFVariant)
		}
	}
	if string(opts.PDFIdentifier) != cfg.pdfIdentifier {
		fail("identifier %q, want %q", opts.PDFIdentifier, cfg.pdfIdentifier)
	}
	if opts.Cache != nil || opts.Stylesheets != nil || opts.Attachments != nil {
		fail("buildOptions opened files")
	}

	fetcher, err := newFetcher(cfg)
	if err != nil {
		// The only mistake it reports: a header without its colon.
		if !strings.Contains(err.Error(), `":" needed`) {
			fail("newFetcher: %v", err)
		}
		return
	}
	if cfg.timeoutSet && (fetcher.Timeout <= 0) {
		fail("timeout %v is not a duration that limits", fetcher.Timeout)
	}
	if cfg.allowedProtocolsSet {
		if fetcher.AllowedProtocols == nil {
			fail("an empty list of protocols means no protocol, not any")
		}
		seen := map[string]bool{}
		for _, p := range fetcher.AllowedProtocols {
			if p != strings.ToLower(strings.TrimSpace(p)) || seen[p] {
				fail("protocol %q is not a stripped lower-case name, or is repeated", p)
			}
			seen[p] = true
		}
	}
	if !cfg.allowedProtocolsSet && fetcher.AllowedProtocols != nil {
		fail("protocols were restricted without the option")
	}
	if len(cfg.httpHeaders) > 0 && fetcher.Header == nil {
		fail("headers were dropped")
	}
}

// FuzzRun converts a small document with any combination of options that
// touches no file: the status is one of the three the command documents, a
// success writes a PDF, and nothing panics or exits.
func FuzzRun(f *testing.F) {
	for _, args := range [][]string{
		nil,
		{"-z", "2", "-j", "5", "-D", "72"},
		{"--pdf-variant", "pdf/a-3b", "--pdf-tags", "--pdf-forms"},
		{"--pdf-variant", "pdf/ua-1", "--uncompressed-pdf", "--full-fonts", "--hinting"},
		{"-v", "--custom-metadata", "-p", "--optimize-images"},
		{"-d", "-m", "screen", "-e", "latin-1"},
		{"-q", "--output-intent", "srgb", "--pdf-identifier", "x", "--pdf-version", "1.4"},
		{"-z", "10000"}, {"-z", "0.001"}, {"-D", "9223372036854775807"}, {"-j", "-1"},
		{"--output-intent", "device-cmyk", "-u", ""}, {"-u", "http://u:pw@example.invalid/"},
		{"--allowed-protocols", "", "--no-http-redirects", "-t", "1"},
	} {
		f.Add(strings.Join(args, "\x00"))
	}
	const document = `<!doctype html><title>t</title><style>@page{size:100px 60px}</style>` +
		`<p style="color:red">text <a href="#a">link</a></p><input value=x><img src="data:image/gif;base64,R0lGODlhAQABAAAAACH5BAEKAAEALAAAAAABAAEAAAICTAEAOw==">`
	f.Fuzz(func(t *testing.T, joined string) {
		args := strings.Split(joined, "\x00")
		cfg, err := parseArgs(append(slices.Clone(args), "-", "-"))
		if err != nil || cfg.action != kindBool {
			return
		}
		if cfg.cacheFolder != "" || cfg.stylesheets != nil || cfg.attachments != nil || cfg.xmpMetadata != nil ||
			cfg.input != "-" || cfg.output != "-" {
			return // these name files, which a fuzzer has no business touching
		}
		var stdout, stderr bytes.Buffer
		code := run(append(slices.Clone(args), "-", "-"), strings.NewReader(document), &stdout, &stderr)
		switch code {
		case 0:
			if !bytes.HasPrefix(stdout.Bytes(), []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimRight(stdout.Bytes(), "\r\n"), []byte("%%EOF")) {
				t.Fatalf("run %q: exit 0 without a complete PDF: %.40q", args, stdout.Bytes())
			}
		case 1:
			// Warnings may come first; the error is the last line.
			lines := strings.Split(strings.TrimRight(stderr.String(), "\n"), "\n")
			if stdout.Len() != 0 || !strings.HasPrefix(lines[len(lines)-1], "pdfgen: ") {
				t.Fatalf("run %q: exit 1 with stdout %.40q, stderr %.80q", args, stdout.Bytes(), stderr.Bytes())
			}
		default:
			t.Fatalf("run %q: exit status %d", args, code)
		}
		if bytes.Contains(stderr.Bytes(), []byte("pw@")) {
			t.Fatalf("run %q: a password in %q", args, stderr.Bytes())
		}
	})
}
