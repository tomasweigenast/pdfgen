package svg

import (
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func init() {
	tags["image"] = drawImage
}

// drawImage draws an image element, a raster image or another SVG
// document, in the box given by its size, its position and its
// preserveAspectRatio attribute.
func drawImage(s *SVG, node *Node, fontSize float64) {
	x, y := s.point(node.Get("x", ""), node.Get("y", ""), fontSize)
	s.stream.Transform(1, 0, 0, 1, x, y)
	baseURL := node.Attrib[xmlBase]
	if baseURL == "" {
		baseURL = s.url
	}
	url := node.Href(baseURL)
	if s.env.GetImage == nil {
		return
	}
	image, err := s.env.GetImage(url, "image/*", images.OrientationFromImage)
	if err != nil {
		if urls.IsFatal(err) {
			// The fetcher asks for the rendering to stop: drawing is what
			// leaves the document without a way to return the error.
			s.stream.SetFatal(err)
		}
		fail("%v", err)
	}
	if image == nil {
		return
	}

	width, height := s.point(node.Get("width", ""), node.Get("height", ""), fontSize)
	iw, ih, ratio := image.IntrinsicSize(1, fontSize)
	var intrinsicWidth, intrinsicHeight float64
	switch {
	case iw.IsAuto() && ih.IsAuto():
		switch {
		case ratio.IsAuto() || (width == 0 && height == 0):
			intrinsicWidth, intrinsicHeight = 300, 150
		case width == 0:
			intrinsicWidth, intrinsicHeight = ratio.V*height, height
		default:
			intrinsicWidth, intrinsicHeight = width, width/ratio.V
		}
	case iw.IsAuto():
		if ratio.IsAuto() {
			fail("an image without width needs a ratio")
		}
		intrinsicWidth, intrinsicHeight = ratio.V*ih.V, ih.V
	case ih.IsAuto():
		if ratio.IsAuto() {
			fail("an image without height needs a ratio")
		}
		intrinsicWidth, intrinsicHeight = iw.V, iw.V/ratio.V
	default:
		intrinsicWidth, intrinsicHeight = iw.V, ih.V
	}

	// Calculate the final dimensions while preserving the aspect ratio.
	switch {
	case width != 0 && height == 0:
		if ratio.IsAuto() {
			fail("an image without height needs a ratio")
		}
		height = width / ratio.V
	case height != 0 && width == 0:
		if ratio.IsAuto() {
			fail("an image without width needs a ratio")
		}
		width = height * ratio.V
	default:
		if width == 0 {
			width = intrinsicWidth
		}
		if height == 0 {
			height = intrinsicHeight
		}
	}

	scaleX, scaleY, translateX, translateY := preserveRatio(
		s, node, fontSize, width, height, []float64{0, 0, intrinsicWidth, intrinsicHeight})
	s.stream.Rectangle(0, 0, width, height)
	s.stream.Clip(false)
	s.stream.EndPath()
	s.stream.PushState()
	s.stream.Transform(scaleX, 0, 0, scaleY, translateX, translateY)
	rendering, ok := node.Attrib["image-rendering"]
	if !ok {
		rendering = "auto"
	}
	if nested, ok := image.(*Image); ok {
		// Nested documents count their nodes and their nesting with those
		// of this one: a document including itself, or a server answering
		// each URL with a document including another URL, would otherwise
		// nest images until the memory is exhausted.
		nested.draw(s.stream, intrinsicWidth, intrinsicHeight, s.visited, s.depth)
	} else {
		image.Draw(s.stream, intrinsicWidth, intrinsicHeight, rendering)
	}
	s.stream.PopState()
}
