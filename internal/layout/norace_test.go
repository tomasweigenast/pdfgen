//go:build !race

package layout_test

// raceEnabled tells whether the tests run under the race detector, which
// slows them down several times.
const raceEnabled = false
