package layout

// SplitAgain makes the layout of ctx work out every split of a line and
// every measure of a text again instead of reusing them.
func SplitAgain(ctx *Context) { ctx.splitAgain = true }
