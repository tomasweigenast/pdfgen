package layout

import "testing"

// LimitFlexGridLayouts lowers the base work of flex and grid container
// layouts that an outermost container may cause, until the test ends.
func LimitFlexGridLayouts(t testing.TB, base int) {
	t.Helper()
	old := flexGridWorkBase
	flexGridWorkBase = base
	t.Cleanup(func() { flexGridWorkBase = old })
}

// RaceSlowdown is the factor that the race detector adds to the wall-clock
// limits of the layout tests.
const RaceSlowdown = raceSlowdown
