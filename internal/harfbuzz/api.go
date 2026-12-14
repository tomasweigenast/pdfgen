// Package harfbuzz shapes and subsets SFNT fonts using statically linked HarfBuzz.
//
// Faces and fonts are immutable and may be shared across goroutines. A Shaper
// is scratch space for one goroutine at a time, including calls to Close.
// Close resources explicitly. The zero values represent closed resources.
package harfbuzz

import "errors"

//go:generate go run ../tools/vendorharfbuzz

var (
	ErrUnavailable  = errors.New("harfbuzz: cgo is unavailable")
	ErrInvalidFont  = errors.New("harfbuzz: invalid SFNT or collection index")
	ErrInvalidInput = errors.New("harfbuzz: invalid argument")
	ErrShortBuffer  = errors.New("harfbuzz: insufficient glyph capacity")
	ErrClosed       = errors.New("harfbuzz: resource is closed")
	ErrNative       = errors.New("harfbuzz: native operation failed")
)

// Tag packs a four-byte OpenType tag or ISO 15924 script code. It returns
// zero for strings of other lengths.
func Tag(s string) uint32 {
	if len(s) != 4 {
		return 0
	}
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

// Direction is the run's writing direction.
type Direction uint32

const (
	LTR Direction = 4 + iota
	RTL
	TTB
	BTT
)

// ClusterLevel controls grouping of characters into clusters.
type ClusterLevel uint32

const (
	MonotoneGraphemes ClusterLevel = iota
	MonotoneCharacters
	Characters
	Graphemes
)

// BufferFlags customize segment boundaries and treatment of default ignorables.
type BufferFlags uint32

const (
	BeginningOfText BufferFlags = 1 << iota
	EndOfText
	PreserveDefaultIgnorables
	RemoveDefaultIgnorables
	NoDottedCircle
)

// Feature applies an OpenType feature to the half-open range of UTF-8 byte
// clusters [Start, End) in Run.Text. Use 0 and GlobalEnd for the entire run.
type Feature struct {
	Tag, Value, Start, End uint32
}

// GlobalEnd is the exclusive end of an unbounded feature range.
const GlobalEnd = ^uint32(0)

// Run describes an item within UTF-8 text. Both Offset and Length are byte
// counts. Text outside the item supplies context. Invalid UTF-8 is replaced
// by HarfBuzz. Script is a four-byte ISO 15924 code, or zero to guess it.
// Use an explicit Language for locale-specific shaping. The empty language
// uses the deterministic default "und".
type Run struct {
	Text           string
	Offset, Length int
	Direction      Direction
	Script         uint32
	Language       string
	Features       []Feature
	Flags          BufferFlags
	ClusterLevel   ClusterLevel
	// VerticalOrigins adds each glyph's top-to-bottom origin back to its
	// offsets, as Font.AddVerticalOrigins does, so that TTB runs keep only
	// the font's own adjustments.
	VerticalOrigins bool
}

// Glyph holds the ID, UTF-8 byte cluster in Run.Text, and scaled positions of
// one glyph in visual order.
type Glyph struct {
	ID, Cluster                          uint32
	XAdvance, YAdvance, XOffset, YOffset int32
}

// SubsetFlags configure subsetting. The default removes hinting, compacts
// glyph IDs in caller order and keeps layout tables.
type SubsetFlags uint32

const (
	KeepHinting SubsetFlags = 1 << iota
	DropLayout
	RetainGIDs
	DesubroutinizeCFF
	KeepNotdefOutline
)

// AxisValue sets a variation axis, by its four-byte tag, to a value in the
// axis's design units, as fvar gives them.
type AxisValue struct {
	Tag   uint32
	Value float32
}
