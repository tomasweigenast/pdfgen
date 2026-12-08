package layout

import "testing"

// LimitFlexGridLayouts lowers the base number of flex and grid container
// layouts that an outermost container may cause, until the test ends.
func LimitFlexGridLayouts(t testing.TB, base int) {
	t.Helper()
	old := flexGridLayoutBase
	flexGridLayoutBase = base
	t.Cleanup(func() { flexGridLayoutBase = old })
}
