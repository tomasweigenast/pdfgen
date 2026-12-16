package svg

import (
	"fmt"
	"math"

	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

func init() {
	paintMask = paintMaskNode
}

// maskGroupNodes is the cost of the group of a use of a mask in drawn nodes:
// a group holds kilobytes of memory while the document is written.
const maskGroupNodes = 8

// paintMaskNode applies the mask element to node as a soft mask: a
// luminosity one, or an alpha one when its mask-type is alpha (CSS Masking
// 1 §8.1).
//
// The value given as fontSize is the opacity of the node, as the caller
// passes it. The mask element is changed in place: it becomes a group, and
// its position and size are replaced by the computed ones.
func paintMaskNode(s *SVG, node, mask *Node, fontSize float64) {
	if s.stream != nil && s.stream.NoTransparency() {
		s.stream.WarnOnce("effects-transparency",
			"Filters and masks need transparency, which the PDF variant forbids: they are left out")
		return
	}
	s.remember(mask)
	mode := "luminosity"
	if mask.Get("mask-type", "") == "alpha" {
		mode = "alpha"
	}
	mask.SetTag("g")

	userSpace := mask.Get("maskUnits", "") == "userSpaceOnUse"
	var widthRef, heightRef float64
	if userSpace {
		widthRef, heightRef = s.innerWidth, s.innerHeight
	} else {
		widthRef, heightRef = s.point(node.Get("width", ""), node.Get("height", ""), fontSize)
	}

	mask.Attrib["x"] = formatFloat(size(mask.Get("x", "-10%"), fontSize, widthRef))
	mask.Attrib["y"] = formatFloat(size(mask.Get("y", "-10%"), fontSize, heightRef))
	mask.Attrib["height"] = formatFloat(size(mask.Get("height", "120%"), fontSize, heightRef))
	mask.Attrib["width"] = formatFloat(size(mask.Get("width", "120%"), fontSize, widthRef))

	var x, y, width, height float64
	if userSpace {
		x, y = size(mask.Attrib["x"], none, none), size(mask.Attrib["y"], none, none)
		width, height = size(mask.Attrib["width"], none, none), size(mask.Attrib["height"], none, none)
		mask.Attrib["viewBox"] = fmt.Sprintf("%s %s %s %s",
			mask.Attrib["x"], mask.Attrib["y"], mask.Attrib["width"], mask.Attrib["height"])
	} else {
		width, height = widthRef, heightRef
	}

	// Each use of a mask draws its content again in a group of its own: a
	// mask whose content uses masks fans out. The group counts as
	// maskGroupNodes nodes, for the document and against the limit of
	// the image.
	s.visitGroup(maskGroupNodes)
	svgStream := s.stream
	s.stream = s.stream.SetAlphaState(x, y, width, height, mode)
	s.drawNode(mask, fontSize, true, nil)
	s.stream = svgStream
}

// MaskElement returns the mask element of the document with the given id
// as the image of a mask layer of an HTML box, mask-image: url(#id) (CSS
// Masking 1 §6.1), and whether its mask-type is alpha rather than
// luminance. ok is false when the document has no mask element with this
// id.
//
// The image is drawn with the size of the border box of the masked box,
// its object bounding box, at the origin of that box: it draws the
// children of the mask element in the mask region, which can overflow the
// box.
func (i *Image) MaskElement(id string) (img images.Image, alpha, ok bool) {
	mask := i.svg.masks.get(id)
	if mask == nil || mask.Tag() != "mask" {
		return nil, false, false
	}
	return &maskImage{image: i, mask: mask}, mask.Get("mask-type", "") == "alpha", true
}

// maskImage is the image of a mask element, see [Image.MaskElement].
type maskImage struct {
	image *Image
	mask  *Node
}

// IntrinsicSize returns auto sizes: the mask is drawn at the size of the
// masked box.
func (m *maskImage) IntrinsicSize(_, _ float64) (w, h, ratio units.MaybeFloat) {
	auto := units.MaybeFloat{Auto: true}
	return auto, auto, auto
}

// Draw draws the children of the mask element for an object bounding box
// of w×h at the origin of s. A mask that fails to draw is reported and
// left out.
func (m *maskImage) Draw(s *stream.Stream, w, h float64, _ string) {
	if !s.NodesLeft() {
		return
	}
	checkpoint := s.Checkpoint()
	defer func() {
		if r := recover(); r != nil {
			s.Rollback(checkpoint)
			logging.Errorf(s.Logger(), "Failed to render SVG mask of %s", m.image.baseURL)
			logging.Debugf(s.Logger(), "Error while rendering SVG mask: %v", r)
		}
	}()
	m.image.svg.drawMask(s, m.mask, w, h, m.image.baseURL)
}

// drawMask draws the children of the mask element for an object bounding
// box of width×height at the origin of st, clipped to the mask region
// (CSS Masking 1 §8.1). The user space is the one of the box, in pixels.
func (s *SVG) drawMask(st *stream.Stream, mask *Node, width, height float64, baseURL string) {
	saved := *s
	defer func() { *s = saved }()
	if s.rewrites == nil {
		s.rewrites = &rewriteLog{}
		defer func(log *rewriteLog) {
			for i := len(log.undo) - 1; i >= 0; i-- {
				log.undo[i]()
			}
		}(s.rewrites)
	}
	s.stream = st
	s.textChunks, s.textStream = nil, nil
	s.letters = nil
	s.concreteWidth, s.concreteHeight = width, height
	s.innerWidth, s.innerHeight = width, height
	s.normalizedDiagonal = math.Hypot(width, height) / math.Sqrt2
	s.innerDiagonal = s.normalizedDiagonal
	s.baseURL = baseURL
	s.visited = new(int)
	s.depth = 0

	fontSize := size("12pt", none, none)
	// The region is given in the user space, or as fractions of the
	// bounding box.
	region := func(key, initial string, reference float64) float64 {
		if mask.Get("maskUnits", "") == "userSpaceOnUse" {
			return size(mask.Get(key, initial), fontSize, reference)
		}
		return size(mask.Get(key, initial), fontSize, 1) * reference
	}
	x, y := region("x", "-10%", width), region("y", "-10%", height)
	w, h := region("width", "120%", width), region("height", "120%", height)
	if !(w > 0 && h > 0) {
		return
	}
	st.PushState()
	defer st.PopState()
	st.Rectangle(x, y, w, h)
	st.Clip(false)
	st.EndPath()
	if mask.Get("maskContentUnits", "") == "objectBoundingBox" {
		// Lengths, percentages included, are fractions of the box.
		st.Transform(width, 0, 0, height, 0, 0)
		s.innerWidth, s.innerHeight = 1, 1
		s.innerDiagonal = 1
	}
	for _, child := range mask.Children() {
		s.drawNode(child, fontSize, true, nil)
	}
}
