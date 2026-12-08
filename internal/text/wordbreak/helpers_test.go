package wordbreak

import "errors"

var errTest = errors.New("loader failed")

// RegisterForTest registers a loader and returns a function that restores
// the previous state.
func RegisterForTest(script Script, load Loader) (restore func()) {
	prev := registry[script].Load()
	wasRegistered := registered.Load()
	Register(script, load)
	return func() {
		registry[script].Store(prev)
		registered.Store(wasRegistered)
	}
}
