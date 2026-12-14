//go:build !cgo

package harfbuzz

// Face represents an SFNT face.
type Face struct{}

// Font represents a face at a scale and variation instance.
type Font struct{}

// Shaper holds scratch space for a single worker.
type Shaper struct{}

// Subset owns the result of subsetting a face.
type Subset struct{}

// Available reports whether the native implementation is present.
func Available() bool { return false }

// NewFace returns ErrUnavailable.
func NewFace([]byte, uint32) (*Face, error) { return nil, ErrUnavailable }

// NewFaceWithRelease returns ErrUnavailable. The caller retains ownership.
func NewFaceWithRelease([]byte, uint32, func()) (*Face, error) { return nil, ErrUnavailable }

// NewFont returns ErrUnavailable.
func NewFont(*Face, int32, int32, []int32) (*Font, error) { return nil, ErrUnavailable }

// NewShaper returns ErrUnavailable.
func NewShaper() (*Shaper, error) { return nil, ErrUnavailable }

// NewSubsetInstance returns ErrUnavailable.
func NewSubsetInstance(*Face, []uint32, SubsetFlags, []AxisValue) (*Subset, error) {
	return nil, ErrUnavailable
}

// NewSubset returns ErrUnavailable.
func NewSubset(*Face, []uint32, SubsetFlags) (*Subset, error) { return nil, ErrUnavailable }

// Upem returns zero.
func (*Face) Upem() uint32 { return 0 }

// GlyphCount returns zero.
func (*Face) GlyphCount() uint32 { return 0 }

// AxisCount returns zero.
func (*Face) AxisCount() uint32 { return 0 }

// Close releases the face.
func (*Face) Close() {}

// Close releases the font.
func (*Font) Close() {}

// Close releases the shaping context.
func (*Shaper) Close() {}

// Close releases the subset.
func (*Subset) Close() {}

// Shape returns ErrUnavailable.
func (*Shaper) Shape(*Font, []Run, []Glyph, []int) (int, error) { return 0, ErrUnavailable }

// Bytes returns ErrUnavailable.
func (*Subset) Bytes() ([]byte, error) { return nil, ErrUnavailable }

// HasGlyph returns false.
func (*Face) HasGlyph(rune) bool { return false }

// ShapeEach returns ErrUnavailable.
func (*Shaper) ShapeEach([]*Font, []Run, []Glyph, []int) (int, error) { return 0, ErrUnavailable }

// AddVerticalOrigins returns ErrUnavailable.
func (*Font) AddVerticalOrigins([]Glyph) error { return ErrUnavailable }
