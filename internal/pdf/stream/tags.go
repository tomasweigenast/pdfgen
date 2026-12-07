package stream

import "github.com/tomasweigenast/pdfgen/internal/pdf/writer"

// Mark is a marked-content sequence opened while drawing a page: the
// structure type it was opened with and its marked-content identifier,
// unique in the content of the page (ISO 32000-1 §14.7.4.4).
type Mark struct {
	Tag  string
	MCID int
}

// Tags records the marked-content sequences that drawing a page opens, by
// the element each one tags, to build the structure tree of a tagged PDF
// file. The streams cloned from a stream share its Tags; a nil Tags draws
// untagged content.
//
// Elements are keys compared with ==: drawing passes the pointer of the box
// it paints.
type Tags struct {
	marks map[any]Mark
	next  int
}

// Len returns the number of recorded sequences that were not taken yet.
func (t *Tags) Len() int { return len(t.marks) }

// Count returns the number of sequences recorded on the page, which is also
// the next marked-content identifier.
func (t *Tags) Count() int { return t.next }

// Lookup returns the sequence recorded for element.
func (t *Tags) Lookup(element any) (Mark, bool) {
	m, ok := t.marks[element]
	return m, ok
}

// Take returns the sequence recorded for element and forgets it, so that
// building the structure tree can check that every sequence found its
// structure element.
func (t *Tags) Take(element any) (Mark, bool) {
	m, ok := t.marks[element]
	if ok {
		delete(t.marks, element)
	}
	return m, ok
}

func (t *Tags) record(element any, tag string) Mark {
	if t.marks == nil {
		t.marks = make(map[any]Mark)
	}
	m := Mark{Tag: tag, MCID: t.next}
	t.next++
	t.marks[element] = m
	return m
}

// Tags returns the record of the marked-content sequences of s, nil when its
// content is not tagged.
func (s *Stream) Tags() *Tags { return s.opts.Tags }

// Marked draws fn inside a marked-content sequence of type tag, with the
// next marked-content identifier of the page, and records it for element. It
// only calls fn when the content is not tagged.
//
// element must be comparable.
func (s *Stream) Marked(element any, tag string, fn func()) {
	t := s.opts.Tags
	if t == nil {
		fn()
		return
	}
	m := t.record(element, tag)
	props := writer.NewDict()
	props.Set("MCID", writer.Int(m.MCID))
	s.BeginMarkedContent(tag, props)
	fn()
	s.EndMarkedContent()
}

// Artifact draws fn as an artifact, content that is not part of the logical
// structure such as backgrounds, borders and shadows (ISO 32000-1 §14.8.2.2).
// It only calls fn when the content is not tagged.
func (s *Stream) Artifact(fn func()) {
	if s.opts.Tags == nil {
		fn()
		return
	}
	s.BeginMarkedContent("Artifact", nil)
	fn()
	s.EndMarkedContent()
}
