package subset

import "time"

// raceSlowdown is the factor applied to wall-clock limits under the race
// detector, which slows execution several times over and more on loaded
// runners. A cost explosion still exceeds the scaled limit by orders of
// magnitude.
const raceSlowdown = 5

// timeLimit returns d, scaled for the race detector when it is enabled.
func timeLimit(d time.Duration) time.Duration {
	if raceEnabled {
		return d * raceSlowdown
	}
	return d
}
