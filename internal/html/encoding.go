package html

import (
	"bytes"
	"fmt"
	"log/slog"

	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/encoding/unicode/utf32"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// metaPrescanLimit is the number of bytes searched for an encoding
// declaration (HTML Living Standard §13.2.3.2).
const metaPrescanLimit = 1024

var bomEncodings = []struct {
	mark string
	name string
	enc  encoding.Encoding
}{
	{"\xef\xbb\xbf", "utf-8", unicode.UTF8},
	{"\xff\xfe\x00\x00", "utf-32le", utf32.UTF32(utf32.LittleEndian, utf32.IgnoreBOM)},
	{"\x00\x00\xfe\xff", "utf-32be", utf32.UTF32(utf32.BigEndian, utf32.IgnoreBOM)},
	{"\xff\xfe", "utf-16le", unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)},
	{"\xfe\xff", "utf-16be", unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)},
}

// DetectEncoding picks the character encoding of an HTML byte stream and
// returns it with its canonical name, along with the number of leading
// bytes taken by a byte order mark.
//
// In order of precedence: a byte order mark, the override, the encoding the
// transport announced, an encoding declared by a meta element in the first
// 1024 bytes, and finally windows-1252. Labels that are not known encodings are skipped, and so are the
// labels of the replacement encoding (WHATWG Encoding §4.2), which would
// decode the whole document as one U+FFFD: the text is kept and a warning
// goes to the default logger. The tentative guesses of the HTML Living
// Standard that need a second parse, such as a declaration found after the prescan window, are
// not followed.
func DetectEncoding(data []byte, override, transport string) (enc encoding.Encoding, name string, bomLen int) {
	return detectEncoding(nil, data, override, transport)
}

func detectEncoding(logger *slog.Logger, data []byte, override, transport string) (enc encoding.Encoding, name string, bomLen int) {
	for _, b := range bomEncodings {
		if bytes.HasPrefix(data, []byte(b.mark)) {
			return b.enc, b.name, len(b.mark)
		}
	}
	for _, label := range []string{override, transport} {
		if label == "" {
			continue
		}
		enc, name := charset.Lookup(label)
		if name == "replacement" {
			warnReplacement(logger, fmt.Sprintf("charset %q", label))
			continue
		}
		if enc != nil {
			return enc, name, 0
		}
	}
	prescan := data[:min(len(data), metaPrescanLimit)]
	enc, name, _ = charset.DetermineEncoding(prescan, "")
	if name == "replacement" {
		warnReplacement(logger, "the charset declared by a meta element")
		// The prescan stops at the first meta whose label is known. Blank
		// out the replacement labels so that it goes on as after an
		// unknown label, to a later meta or to the default.
		enc, name, _ = charset.DetermineEncoding(hideReplacementLabels(prescan), "")
	}
	return enc, name, 0
}

// replacementLabels are the labels of the replacement encoding (WHATWG
// Encoding §4.2), longest first so that a label is never hidden only in part.
var replacementLabels = []string{"iso-2022-cn-ext", "csiso2022kr", "iso-2022-cn", "iso-2022-kr", "replacement", "hz-gb-2312"}

// hideReplacementLabels returns a copy of b where every replacement label,
// in any ASCII case, is overwritten with the same number of "x", an
// unknown label.
func hideReplacementLabels(b []byte) []byte {
	out := bytes.Clone(b)
	// Only ASCII is lowered, which keeps the offsets of both slices equal.
	lower := []byte(asciiLower(string(out)))
	for _, label := range replacementLabels {
		for i := 0; ; {
			j := bytes.Index(lower[i:], []byte(label))
			if j < 0 {
				break
			}
			for k := i + j; k < i+j+len(label); k++ {
				out[k], lower[k] = 'x', 'x'
			}
			i += j + len(label)
		}
	}
	return out
}

func warnReplacement(logger *slog.Logger, what string) {
	logging.Warnf(logger, "Ignored %s: it names the replacement encoding, which would discard the document text", what)
}

// decode converts an HTML byte stream to UTF-8. Bytes that are invalid in
// the detected encoding become U+FFFD.
func decode(logger *slog.Logger, data []byte, override, transport string) (text, name string, err error) {
	enc, name, bomLen := detectEncoding(logger, data, override, transport)
	out, err := enc.NewDecoder().Bytes(data[bomLen:])
	if err != nil {
		return "", name, err
	}
	return string(out), name, nil
}
