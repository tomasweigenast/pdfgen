package props

// FilterFunction is one function of a filter list (Filter Effects 1 §5):
// its name and its amount, a number where 1 is 100%.
type FilterFunction struct {
	Name   Keyword
	Amount float64
}

// Filters is the value of filter, its functions in order. It is empty for
// none.
type Filters []FilterFunction

func (FilterFunction) isValue() {}
func (Filters) isValue()        {}
