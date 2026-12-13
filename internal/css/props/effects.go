package props

// FilterFunction is one function of a filter list (Filter Effects 1 §13).
type FilterFunction struct {
	Name Keyword
	// Amount is the argument of the functions that take a number, where 1
	// is 100%, and the angle of hue-rotate(), in radians.
	Amount float64
	// Length is the standard deviation of blur().
	Length Length
	// Shadow is the shadow of drop-shadow(), whose Blur is a blur radius,
	// twice the standard deviation, as for text-shadow.
	Shadow TextShadow
}

// Filters is the value of filter, its functions in order. It is empty for
// none.
type Filters []FilterFunction

func (FilterFunction) isValue() {}
func (Filters) isValue()        {}
