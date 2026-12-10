//go:build !race

package linebreak

// timeScale stretches the time limits of tests, which the race detector
// slows down many times.
const timeScale = 1
