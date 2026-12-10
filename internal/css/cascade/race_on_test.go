//go:build race

package cascade_test

// The race detector slows cascading by an order of magnitude, which makes
// wall-clock thresholds meaningless.
const raceEnabled = true
