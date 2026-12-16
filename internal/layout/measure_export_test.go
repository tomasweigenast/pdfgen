package layout

import "testing"

// WithoutMeasureCache makes the layout of ctx measure flex and grid items and
// the content widths of containers again instead of reusing the measures.
func WithoutMeasureCache(ctx *Context) { ctx.measures.disabled = true }

// MeasureCacheSizes is the largest number of entries that each map of a
// measure cache held: the measures, the boxes copied, the boxes checked and
// the content widths.
type MeasureCacheSizes struct{ Results, Origins, Safe, Widths int }

// WatchMeasureCache returns the largest sizes that the measure cache of ctx
// reaches while it lays out a document.
func WatchMeasureCache(ctx *Context) *MeasureCacheSizes {
	sizes := &MeasureCacheSizes{}
	ctx.measures.watch = func(m *measureCache) {
		sizes.Results = max(sizes.Results, len(m.results))
		sizes.Origins = max(sizes.Origins, len(m.origins))
		sizes.Safe = max(sizes.Safe, len(m.safe))
		sizes.Widths = max(sizes.Widths, len(m.widths))
	}
	return sizes
}

// LimitMeasureEntries lowers the bound of each map of the measure cache
// until the test ends.
func LimitMeasureEntries(t testing.TB, n int) {
	t.Helper()
	old := maxMeasureEntries
	maxMeasureEntries = n
	t.Cleanup(func() { maxMeasureEntries = old })
}
