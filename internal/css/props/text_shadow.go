package props

// TextShadow is one shadow of text-shadow (CSS Text Decoration 3 §4).
type TextShadow struct {
	X, Y, Blur Length
	Color      Color
}

// TextShadows is a comma-separated list of text shadows, the first one on
// top. It is empty for none.
type TextShadows []TextShadow

func (TextShadow) isValue()  {}
func (TextShadows) isValue() {}
