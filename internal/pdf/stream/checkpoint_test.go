package stream

import (
	"bytes"
	"testing"
)

// Rollback takes back what was drawn since the checkpoint, with the groups
// and graphics states registered, and the state of the stream.
func TestRollbackTakesBackTheDrawing(t *testing.T) {
	s := New(NewResources(nil), Options{})
	s.SetAlpha(0.5, true, nil)
	s.Rectangle(0, 0, 1, 1)
	s.Fill(false)
	before := bytes.Clone(s.Bytes())
	ctm := s.CTM()
	c := s.Checkpoint()

	s.PushState()
	s.Transform(2, 0, 0, 2, 0, 0)
	s.SetAlpha(0.25, true, nil)
	group := s.SetAlphaState(0, 0, 1, 1, "luminosity")
	group.Rectangle(0, 0, 1, 1)
	s.DrawXObject(s.AddGroup(0, 0, 1, 1).ID())
	s.Rollback(c)

	if !bytes.Equal(s.Bytes(), before) {
		t.Errorf("content after the rollback:\n%s\nwant\n%s", s.Bytes(), before)
	}
	if s.CTM() != ctm {
		t.Errorf("CTM %v after the rollback, want %v", s.CTM(), ctm)
	}
	if n := s.res.xObject.len(); n != 0 {
		t.Errorf("%d groups after the rollback", n)
	}
	if n := s.res.extGState.len(); n != 1 {
		t.Errorf("%d graphics states after the rollback, want the one of the first alpha", n)
	}
	// The state is the one of the checkpoint: the first alpha is still
	// set, and drawing goes on from there.
	s.SetAlpha(0.5, true, nil)
	if !bytes.Equal(s.Bytes(), before) {
		t.Errorf("alpha set again after the rollback")
	}
	s.SetAlpha(0.25, true, nil)
	if bytes.Equal(s.Bytes(), before) {
		t.Errorf("alpha of the rolled back drawing still taken as set")
	}
}
