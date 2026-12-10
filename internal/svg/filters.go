package svg

import (
	"strings"
	"unicode"
)

func init() {
	applyFilters = applyFilterPrimitives
}

// applyFilterPrimitives applies the primitives of a filter element that can
// be expressed in PDF: feOffset moves the element and feBlend sets the
// blend mode used to draw it. Other primitives are ignored.
func applyFilterPrimitives(s *SVG, node, filter *Node, fontSize float64) {
	primitives := filter.Children()
	s.charge(len(primitives), segmentsPerUnit, primitiveWeight)
	for _, child := range primitives {
		switch child.Tag() {
		case "feOffset":
			var dx, dy float64
			if filter.Get("primitiveUnits", "") == "objectBoundingBox" {
				if box, ok := s.calculateBoundingBox(node, fontSize, true); ok && box.Valid() {
					dx = size(child.Get("dx", "0"), fontSize, 1) * box[2]
					dy = size(child.Get("dy", "0"), fontSize, 1) * box[3]
				}
			} else {
				dx, dy = s.point(child.Get("dx", "0"), child.Get("dy", "0"), fontSize)
			}
			s.stream.Transform(1, 0, 0, 1, dx, dy)
		case "feBlend":
			mode := strings.ReplaceAll(child.Get("mode", "normal"), "-", " ")
			s.stream.SetBlendMode(strings.ReplaceAll(titleCase(mode), " ", ""))
		}
	}
}

// titleCase capitalizes the first letter of each run of letters and
// lowercases the others.
func titleCase(s string) string {
	var b strings.Builder
	inWord := false
	for _, r := range s {
		isLetter := unicode.IsLetter(r)
		switch {
		case isLetter && !inWord:
			b.WriteRune(unicode.ToTitle(r))
		case isLetter:
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteRune(r)
		}
		inWord = isLetter
	}
	return b.String()
}
