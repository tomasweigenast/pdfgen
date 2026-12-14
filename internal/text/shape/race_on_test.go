//go:build race

package shape

// raceEnabled reports a build with the race detector, which drops pooled
// values at random.
const raceEnabled = true
