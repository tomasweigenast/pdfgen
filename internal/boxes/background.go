package boxes

import (
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/images"
)

// Background holds the resolved color and layers painted behind a box.
type Background struct {
	Color  props.Color
	Layers []BackgroundLayer
	Style  *computed.Style
}

// BackgroundLayer holds the size, position and clipping of one background image.
// Size and Position are relative to the positioning area, in CSS pixels.
type BackgroundLayer struct {
	// Source retains gradient descriptors until painting constructs the image.
	Source props.Image
	Image  images.Image

	Size, Position [2]float64
	Repeat         props.Repeat
	Unbounded      bool

	PaintingArea, PositioningArea Rect
	ClippedBoxes                  []RoundedBox
}

// Mask is the mask of a box (CSS Masking 1 §6): its mask layers,
// composited from the bottom one up.
type Mask struct {
	// Layers are the layers of mask-image, the top one first.
	Layers []MaskLayer
	// Cut reports that mask-image has more layers than are drawn.
	Cut bool
	// Style gives the current color and the image rendering of the layers.
	Style *computed.Style
}

// MaskLayer is a layer of a mask. A layer whose image is none, missing or
// empty is transparent.
type MaskLayer struct {
	Layer BackgroundLayer
	// None reports that the layer is transparent, for none or a reference
	// to an element that is not a mask.
	None bool
	// Luminance uses the luminance of the image instead of its alpha.
	Luminance bool
	// Composite is the operator that composites the layer with the layers
	// below it: add, subtract, intersect or exclude (CSS Masking 1 §6.9).
	Composite props.Keyword
	// Element is the image of the SVG mask element that the layer
	// references, drawn at the origin of Box with its size, in place of
	// Layer.
	Element images.Image
	Box     Rect
}
