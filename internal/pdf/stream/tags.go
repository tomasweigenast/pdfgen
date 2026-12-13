package stream

import (
	"reflect"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// Mark is a marked-content sequence opened while drawing a page: the
// structure type it was opened with and its marked-content identifier,
// unique in the content of the page (ISO 32000-1 §14.7.4.4).
type Mark struct {
	Tag  string
	MCID int
	// Form is the group whose content holds the sequence, nil when it is
	// in the content of the page: a structure element refers to it with a
	// marked-content reference (ISO 32000-1 §14.7.4.3).
	Form *Stream
}

// Tags records the marked-content sequences that drawing a page opens, by
// the element each one tags, to build the structure tree of a tagged PDF
// file. The streams cloned from a stream share its Tags; a nil Tags draws
// untagged content.
//
// Elements are pointers, compared by identity: drawing passes the pointer of
// the box it paints. An element drawn more than once on a page keeps all its
// sequences, in drawing order.
type Tags struct {
	marks map[any][]Mark
	len   int
	next  int
}

// Len returns the number of recorded sequences that were not taken yet.
func (t *Tags) Len() int { return t.len }

// Count returns the number of sequences recorded on the page, which is also
// the next marked-content identifier.
func (t *Tags) Count() int { return t.next }

// Lookup returns the sequences recorded for element, in drawing order.
func (t *Tags) Lookup(element any) []Mark {
	if !isKey(element) {
		return nil
	}
	return t.marks[element]
}

// Take returns the sequences recorded for element, in drawing order, and
// forgets them, so that building the structure tree can check that every
// sequence found its structure element.
func (t *Tags) Take(element any) []Mark {
	if !isKey(element) {
		return nil
	}
	m := t.marks[element]
	delete(t.marks, element)
	t.len -= len(m)
	return m
}

func (t *Tags) record(element any, tag string, form *Stream) Mark {
	if t.marks == nil {
		t.marks = make(map[any][]Mark)
	}
	m := Mark{Tag: tag, MCID: t.next, Form: form}
	t.next++
	t.len++
	t.marks[element] = append(t.marks[element], m)
	return m
}

// isKey reports whether element can identify a marked element: a non-nil
// pointer, which is always comparable, unlike values that may hold slices or
// maps and make a map lookup panic.
func isKey(element any) bool {
	v := reflect.ValueOf(element)
	return v.Kind() == reflect.Pointer && !v.IsNil()
}

// Tags returns the record of the marked-content sequences of s, nil when its
// content is not tagged.
func (s *Stream) Tags() *Tags { return s.opts.Tags }

// Marked draws fn inside a marked-content sequence of type tag, with the
// next marked-content identifier of the page, and records it for element. It
// only calls fn when the content is not tagged.
//
// element must be a non-nil pointer. Content of any other element could not
// be found in the structure tree: it is drawn as an artifact instead.
func (s *Stream) Marked(element any, tag string, fn func()) {
	t := s.opts.Tags
	if t == nil {
		fn()
		return
	}
	if !isKey(element) {
		s.Artifact(fn)
		return
	}
	var form *Stream
	if s.depth > 0 {
		form = s
	}
	m := t.record(element, tag, form)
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

// Untagged draws fn without tagging its content, which belongs to the
// marked-content sequence around it: marked-content sequences and artifacts
// opened by fn are not written.
func (s *Stream) Untagged(fn func()) {
	tags := s.opts.Tags
	s.opts.Tags = nil
	defer func() { s.opts.Tags = tags }()
	fn()
}
