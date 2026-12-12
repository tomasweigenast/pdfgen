package computed

import "github.com/tomasweigenast/pdfgen/internal/css/props"

// OverflowClips reports which axes of the box clip their content: any value
// but visible does. Paged media has no scrolling, so auto and scroll clip like
// hidden (CSS Overflow 3 §3).
func (s *Style) OverflowClips() (x, y bool) {
	return s.OverflowX() != "visible", s.OverflowY() != "visible"
}

// IsScrollContainer reports whether an axis is hidden, scroll or auto. Such a
// box establishes an independent formatting context; clip does not (CSS
// Overflow 3 §3.1).
func (s *Style) IsScrollContainer() bool {
	return isScrollContainerValue(s.OverflowX()) || isScrollContainerValue(s.OverflowY())
}

func isScrollContainerValue(k props.Keyword) bool {
	return k != "visible" && k != "clip"
}

// SetOverflow stores the computed overflow of both axes.
func (s *Style) SetOverflow(x, y props.Keyword) {
	s.Set(props.PropOverflowX, x)
	s.Set(props.PropOverflowY, y)
}
