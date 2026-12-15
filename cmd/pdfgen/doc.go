// Command pdfgen renders an HTML document to PDF.
//
//	pdfgen [options] input output
//
// The input is a file path or a URL, or "-" for standard input. The output
// is a file path, or "-" for standard output. Run pdfgen -h for the options.
//
// # Options
//
// Options may come before, between and after the two arguments. Long
// options are spelled in full: they cannot be abbreviated. Values may be
// attached with = (--dpi=96) or, for short options, directly (-j10), and
// short options without a value may be grouped (-pq).
//
// Some values have a meaning of their own:
//
//   - -t 0 (or less) leaves no time at all: every HTTP request fails at once.
//     Without -t, requests time out after 10 seconds.
//   - -u "" gives the input no base URL, so that relative references are
//     not resolved. Without -u, they resolve against the location of the
//     input, or the current directory for standard input.
//   - -j 0 (or less) is quality 1; values above 100 are 100. Without -j,
//     JPEG images are embedded unchanged.
//
// Connections to loopback, private and link-local addresses are refused
// unless --allow-private-networks is given. pdfgen reads no environment
// variable of its own. The standard ones keep their usual meaning, such as
// HTTP_PROXY, HTTPS_PROXY and NO_PROXY for HTTP requests and the user cache
// directory for the index of system fonts.
//
// # Output
//
// The PDF file is the only thing written to standard output, when the
// output is "-". A file output is written in full or removed: a failed or
// interrupted run leaves no partial file. Messages go to standard error:
// warnings about content that could not be rendered (without -q), the steps
// of the rendering (-v) and debugging messages (-d). Their text is not
// stable and may change in any version. The first line printed by
// --version, "pdfgen VERSION (commit COMMIT)", keeps its format; the output
// of --info does not.
//
// # Exit status
//
// The exit status is stable:
//
//   - 0 when the PDF file is written, even if warnings were printed, and for
//     -h, --version and --info;
//   - 2 when the command line cannot be parsed: an unknown option, a
//     missing value or argument, a value that is not a number or not one
//     of the choices of the option;
//   - 1 when the rendering or the writing fails, including option values
//     that are only checked when used, such as an --http-header without a
//     colon or a stylesheet that cannot be read;
//   - 128 plus the number of the signal when interrupted by SIGINT or
//     SIGTERM.
package main
