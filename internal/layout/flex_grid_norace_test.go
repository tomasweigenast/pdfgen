//go:build !race

package layout_test

// raceSlowdown is the factor applied to the wall-clock limits of the tests
// that bound the work of a layout: the race detector makes it several times
// slower.
const raceSlowdown = 1
