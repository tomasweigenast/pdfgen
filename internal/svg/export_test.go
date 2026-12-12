package svg

// SetMaxCachedLetters sets the number of letter shapes a drawing keeps and
// returns a function that sets it back.
func SetMaxCachedLetters(n int) (restore func()) {
	old := maxCachedLetters
	maxCachedLetters = n
	return func() { maxCachedLetters = old }
}
