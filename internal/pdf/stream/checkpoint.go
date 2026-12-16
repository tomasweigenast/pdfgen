package stream

import (
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/matrix"
)

// Checkpoint is the state of a stream at some point of its drawing, to
// which [Stream.Rollback] returns it.
type Checkpoint struct {
	buf, items                         int
	xObject, extGState, pattern, shade int
	state                              Stream
	ctmStack                           []matrix.Matrix
}

// Checkpoint records the state of s, so that a drawing that fails can be
// taken back with [Stream.Rollback].
func (s *Stream) Checkpoint() Checkpoint {
	c := Checkpoint{
		buf: len(s.buf), items: len(s.starts),
		state:    *s,
		ctmStack: slices.Clone(s.ctmStack),
	}
	if s.res != nil {
		c.xObject, c.extGState = s.res.xObject.len(), s.res.extGState.len()
		c.pattern, c.shade = s.res.pattern.len(), s.res.shading.len()
	}
	return c
}

// Rollback returns s to the state c recorded: what was drawn on s since is
// removed, with the groups, patterns and graphics states registered on it,
// which nothing else refers to.
func (s *Stream) Rollback(c Checkpoint) {
	if len(s.buf) < c.buf || len(s.starts) < c.items {
		return
	}
	buf, starts := s.buf[:c.buf], s.starts[:c.items]
	tj := s.tjElements
	*s = c.state
	s.buf, s.starts, s.tjElements = buf, starts, tj
	s.ctmStack = c.ctmStack
	if s.res != nil {
		s.res.xObject.truncate(c.xObject)
		s.res.extGState.truncate(c.extGState)
		s.res.pattern.truncate(c.pattern)
		s.res.shading.truncate(c.shade)
	}
}
