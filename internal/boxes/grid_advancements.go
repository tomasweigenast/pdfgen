package boxes

// GridAdvancements holds the height already laid out of the grid items that
// were split between pages, keyed by the item position in the grid. It keeps
// the positions in the order they were recorded, because the next page reads
// them in that order.
type GridAdvancements struct {
	heights map[[2]int]float64
	order   [][2]int
}

// NewGridAdvancements returns an empty set of advancements.
func NewGridAdvancements() *GridAdvancements {
	return &GridAdvancements{heights: map[[2]int]float64{}}
}

// Get returns the advancement recorded at key. It is safe on a nil receiver.
func (a *GridAdvancements) Get(key [2]int) (float64, bool) {
	if a == nil {
		return 0, false
	}
	h, ok := a.heights[key]
	return h, ok
}

// Set records the advancement at key. A new key is appended to the recorded
// order; an existing key keeps its place. The receiver must not be nil.
func (a *GridAdvancements) Set(key [2]int, height float64) {
	if _, ok := a.heights[key]; !ok {
		a.order = append(a.order, key)
	}
	a.heights[key] = height
}

// Keys returns the recorded positions in the order they were recorded. It is
// safe on a nil receiver.
func (a *GridAdvancements) Keys() [][2]int {
	if a == nil {
		return nil
	}
	return a.order
}

// Clear removes every advancement. The receiver must not be nil.
func (a *GridAdvancements) Clear() {
	clear(a.heights)
	a.order = a.order[:0]
}

// Clone returns an independent copy of the advancements. It is safe on a nil
// receiver, and then returns an empty set.
func (a *GridAdvancements) Clone() *GridAdvancements {
	c := NewGridAdvancements()
	if a == nil {
		return c
	}
	for _, key := range a.order {
		c.Set(key, a.heights[key])
	}
	return c
}
