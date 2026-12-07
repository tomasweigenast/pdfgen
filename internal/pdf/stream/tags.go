package stream

// Tags records the marked-content sequences that drawing a page opens, by
// the element each one tags, to build the structure tree of a tagged PDF
// file. The streams cloned from a stream share its Tags; a nil Tags draws
// untagged content.
type Tags struct{}

// Tags returns the record of the marked-content sequences of s, nil when its
// content is not tagged.
func (s *Stream) Tags() *Tags { return s.opts.Tags }
