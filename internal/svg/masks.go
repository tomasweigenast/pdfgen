package svg

import "fmt"

func init() {
	paintMask = paintMaskNode
}

// paintMaskNode applies the mask element to node as a luminosity soft mask.
//
// The value given as fontSize is the opacity of the node, as the caller
// passes it. The mask element is changed in place: it becomes a group, and
// its position and size are replaced by the computed ones.
func paintMaskNode(s *SVG, node, mask *Node, fontSize float64) {
	s.remember(mask)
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

	svgStream := s.stream
	s.stream = s.stream.SetAlphaState(x, y, width, height, "luminosity")
	s.drawNode(mask, fontSize, true, nil)
	s.stream = svgStream
}
