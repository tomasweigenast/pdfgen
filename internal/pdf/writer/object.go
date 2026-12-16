package writer

import (
	"bytes"
	"compress/zlib"
	"math"
	"math/big"
	"strconv"
	"sync"
	"unicode/utf16"
)

// Object is a PDF object that can be placed in a dictionary, an array or the
// object table of a [PDF].
type Object interface {
	// appendTo serializes the object. compress is the document-wide default
	// for streams that do not carry their own setting.
	appendTo(dst []byte, compress bool) []byte
}

type (
	// Null is the PDF null object.
	Null struct{}
	// Bool is a PDF boolean.
	Bool bool
	// Int is a PDF integer.
	Int int64
	// Real is a PDF real number. Integral values are written without a
	// fractional part; others with at most six decimals and no trailing zeros.
	Real float64
	// Name is a PDF name without the leading slash. Bytes that are not
	// regular characters are written as #xx (ISO 32000-1 §7.3.5).
	Name string
	// Ref is an indirect reference to the object with the given number. The
	// generation number is always zero.
	Ref struct{ Num int }
	// Array is a PDF array.
	Array []Object
)

func (Null) appendTo(dst []byte, _ bool) []byte { return append(dst, "null"...) }

func (b Bool) appendTo(dst []byte, _ bool) []byte {
	return strconv.AppendBool(dst, bool(b))
}

func (i Int) appendTo(dst []byte, _ bool) []byte { return strconv.AppendInt(dst, int64(i), 10) }

func (r Real) appendTo(dst []byte, _ bool) []byte { return appendReal(dst, float64(r)) }

func (n Name) appendTo(dst []byte, _ bool) []byte { return appendName(dst, string(n)) }

func (r Ref) appendTo(dst []byte, _ bool) []byte {
	dst = strconv.AppendInt(dst, int64(r.Num), 10)
	return append(dst, " 0 R"...)
}

func (a Array) appendTo(dst []byte, compress bool) []byte {
	dst = append(dst, '[')
	for i, o := range a {
		if i > 0 {
			dst = append(dst, ' ')
		}
		dst = appendObject(dst, o, compress)
	}
	return append(dst, ']')
}

// appendObject serializes o, writing a nil Object as null.
func appendObject(dst []byte, o Object, compress bool) []byte {
	if o == nil {
		return append(dst, "null"...)
	}
	return o.appendTo(dst, compress)
}

// appendReal writes f with up to six decimals and trailing zeros stripped.
// Values that round to zero keep the sign and a bare decimal point ("0.",
// "-0."), which readers accept as zero.
//
// PDF has no notation for NaN or infinity, and a token such as "nan" would
// be read as a keyword that ends the object or content stream operand list.
// NaN is written as zero and an infinity as the largest real a reader is
// required to hold (ISO 32000-1 Annex C, 3.403e+38).
func appendReal(dst []byte, f float64) []byte {
	switch {
	case math.IsNaN(f):
		f = 0
	case math.IsInf(f, 1):
		f = math.MaxFloat32
	case math.IsInf(f, -1):
		f = -math.MaxFloat32
	}
	if f == math.Trunc(f) {
		if math.Abs(f) < 1<<63 {
			return strconv.AppendInt(dst, int64(f), 10)
		}
		return append(dst, new(big.Float).SetFloat64(f).Text('f', 0)...)
	}
	s := strconv.AppendFloat(nil, f, 'f', 6, 64)
	// Values that round to an integer at six decimals must read the same as
	// the integral path above: no trailing point and no negative zero.
	s = bytes.TrimSuffix(bytes.TrimRight(s, "0"), []byte("."))
	if len(s) == 2 && s[0] == '-' && s[1] == '0' {
		s = s[1:]
	}
	return append(dst, s...)
}

func appendName(dst []byte, s string) []byte {
	dst = append(dst, '/')
	const hex = "0123456789ABCDEF"
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c >= 0x7f || isDelimiter(c) {
			dst = append(dst, '#', hex[c>>4], hex[c&15])
			continue
		}
		dst = append(dst, c)
	}
	return dst
}

func isDelimiter(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%', '#':
		return true
	}
	return false
}

// String is a PDF string, written either as a literal "(...)" or as a
// hexadecimal "<...>" string.
type String struct {
	b   []byte
	hex bool
}

// Literal returns a literal string holding b. Backslash, parentheses and
// carriage return are escaped (ISO 32000-1 §7.3.4.2): a reader would turn an
// unescaped carriage return, or a CRLF pair, into a single line feed.
func Literal(b []byte) String { return String{b: b} }

// Hex returns a hexadecimal string holding b.
func Hex(b []byte) String { return String{b: b, hex: true} }

// Text returns a text string (ISO 32000-1 §7.9.2.2): a literal string when s
// is pure ASCII, otherwise a hexadecimal string with a UTF-16BE byte order
// mark and encoding.
func Text(s string) String {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return String{b: []byte(s)}
	}
	units := utf16.Encode([]rune(s))
	b := make([]byte, 0, 2+2*len(units))
	b = append(b, 0xfe, 0xff)
	for _, u := range units {
		b = append(b, byte(u>>8), byte(u))
	}
	return String{b: b, hex: true}
}

// Bytes returns the raw bytes held by the string.
func (s String) Bytes() []byte { return s.b }

func (s String) appendTo(dst []byte, _ bool) []byte {
	if s.hex {
		const hex = "0123456789abcdef"
		dst = append(dst, '<')
		for _, c := range s.b {
			dst = append(dst, hex[c>>4], hex[c&15])
		}
		return append(dst, '>')
	}
	dst = append(dst, '(')
	for _, c := range s.b {
		switch c {
		case '\\', '(', ')':
			dst = append(dst, '\\', c)
		case '\r':
			dst = append(dst, '\\', 'r')
		default:
			dst = append(dst, c)
		}
	}
	return append(dst, ')')
}

// Stream is a PDF stream object. Length is always computed, and Filter is
// set to FlateDecode when the stream is compressed.
type Stream struct {
	// Dict holds the extra stream dictionary entries; it may be nil.
	Dict *Dict
	// Data is the stream content before any compression.
	Data []byte
	// Compress overrides [WriteOptions].Compress for this stream when non-nil.
	Compress *bool
}

// compressed tells whether the stream is compressed when the default is
// compress.
func (s *Stream) compressed(compress bool) bool {
	if s.Compress != nil {
		return *s.Compress
	}
	return compress
}

func (s *Stream) appendTo(dst []byte, compress bool) []byte {
	return s.encode(dst, compress, DefaultCompressionLevel)
}

// encode serializes the stream, deflating its data at level when it is
// compressed.
func (s *Stream) encode(dst []byte, compress bool, level int) []byte {
	if s == nil {
		return append(dst, "null"...)
	}
	compress = s.compressed(compress)
	data := s.Data
	d := s.Dict.Clone()
	if compress {
		d.Set("Filter", Name("FlateDecode"))
		data = deflate(data, level)
	}
	d.Set("Length", Int(len(data)))
	dst = d.appendTo(dst, compress)
	dst = append(dst, "\nstream\n"...)
	dst = append(dst, data...)
	return append(dst, "\nendstream"...)
}

// DefaultCompressionLevel is the zlib level that streams are compressed at
// unless [WriteOptions].CompressionLevel says otherwise, the smallest output.
const DefaultCompressionLevel = zlib.BestCompression

// deflaters keeps zlib writers between streams, one pool per level: a writer
// is large to set up, and a reset one gives the same data as a new one.
var deflaters [zlib.BestCompression + 1]sync.Pool

func init() {
	for level := range deflaters {
		deflaters[level].New = func() any {
			zw, _ := zlib.NewWriterLevel(nil, level)
			return zw
		}
	}
}

// deflate compresses b at level, from 1 to 9, so the output does not depend
// on the caller.
func deflate(b []byte, level int) []byte {
	var buf bytes.Buffer
	zw := deflaters[level].Get().(*zlib.Writer)
	zw.Reset(&buf)
	_, _ = zw.Write(b)
	_ = zw.Close()
	deflaters[level].Put(zw)
	return buf.Bytes()
}

// AppendReal appends f formatted as a PDF real number: integral values
// without a fractional part, others with at most six decimals and no
// trailing zeros. Content stream operands use the same format.
func AppendReal(dst []byte, f float64) []byte { return appendReal(dst, f) }

// Append appends the serialization of o to dst, with streams left
// uncompressed. A nil o is written as null.
func Append(dst []byte, o Object) []byte { return appendObject(dst, o, false) }
