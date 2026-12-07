package pdfwriter

import "github.com/tomasweigenast/pdfgen/internal/pdf/writer"

// PDF is a PDF file under construction: its objects, page tree, catalog and
// information dictionary.
type PDF = writer.PDF

// Object is a PDF object that can be placed in a dictionary, an array or the
// object table of a PDF file.
type Object = writer.Object

// Dict is a PDF dictionary that remembers the order of its keys.
type Dict = writer.Dict

// Array is a PDF array.
type Array = writer.Array

// Name is a PDF name, without its leading slash.
type Name = writer.Name

// Ref is an indirect reference to an object of a PDF file.
type Ref = writer.Ref

// String is a PDF string.
type String = writer.String

// Stream is a PDF stream: a dictionary and data, compressed as the file is
// unless its Compress field says otherwise.
type Stream = writer.Stream

// Int is a PDF integer.
type Int = writer.Int

// Real is a PDF real number.
type Real = writer.Real

// Bool is a PDF boolean.
type Bool = writer.Bool

// Null is the PDF null object.
type Null = writer.Null

// NewDict builds a dictionary from alternating keys and values. Keys are
// Name or string; values are any Object or an int, int64, float64, bool or
// nil (written as null). It panics on malformed arguments.
func NewDict(kv ...any) *Dict { return writer.NewDict(kv...) }

// Text returns a PDF text string holding s: a literal string when s is pure
// ASCII, otherwise a UTF-16BE string with a byte order mark.
func Text(s string) String { return writer.Text(s) }
