package boxes

// Limits exported for the tests of package boxes_test.
const (
	MaxSpan           = maxSpan
	MaxRowSpan        = maxRowSpan
	MaxSpannedColumns = maxSpannedColumns
	MaxGeneratedText  = maxGeneratedText
)

// RunningElementCopy returns the copy of a running element that a page
// margin shows with all-once.
func (b *Builder) RunningElementCopy(running Box) Box {
	return b.runningElementCopy(running, "all-once", contentList{})
}
