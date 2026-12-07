package stream

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

type element struct{ name string }

func newTaggedStream() (*Stream, *Tags) {
	tags := &Tags{}
	return New(NewResources(writer.Ref{Num: 9}), Options{Tags: tags}), tags
}

func TestMarkedAndArtifactWithoutTagsOnlyDraw(t *testing.T) {
	s := newTestStream()
	if s.Tags() != nil {
		t.Fatal("Tags() is not nil for an untagged stream")
	}
	s.Marked(&element{}, "Span", func() { s.Rectangle(0, 0, 1, 1) })
	s.Artifact(func() { s.Fill(false) })
	assertContent(t, s, "0 0 1 1 re\nf")
}

func TestMarkedContentIdentifiersAreConsecutive(t *testing.T) {
	s, tags := newTaggedStream()
	a, b, c := &element{"a"}, &element{"b"}, &element{"c"}
	s.Marked(a, "Span", func() { s.Rectangle(0, 0, 1, 1) })
	s.Artifact(func() { s.Fill(false) })
	s.Marked(b, "Figure", func() {})
	s.Marked(c, "Span", func() { s.EndPath() })
	assertContent(t, s, "/Span\n<</MCID 0>>\nBDC\n0 0 1 1 re\nEMC\n"+
		"/Artifact\nBMC\nf\nEMC\n"+
		"/Figure\n<</MCID 1>>\nBDC\nEMC\n"+
		"/Span\n<</MCID 2>>\nBDC\nn\nEMC")

	if tags.Count() != 3 || tags.Len() != 3 {
		t.Fatalf("Count() = %d, Len() = %d, want 3 and 3", tags.Count(), tags.Len())
	}
	for _, want := range []struct {
		el   *element
		mark Mark
	}{{a, Mark{"Span", 0}}, {b, Mark{"Figure", 1}}, {c, Mark{"Span", 2}}} {
		if got, ok := tags.Lookup(want.el); !ok || got != want.mark {
			t.Errorf("Lookup(%s) = %v, %v; want %v", want.el.name, got, ok, want.mark)
		}
	}
	if _, ok := tags.Lookup(&element{"a"}); ok {
		t.Error("Lookup found an element that was not marked")
	}
}

func TestMarkedContentIsBalanced(t *testing.T) {
	s, _ := newTaggedStream()
	s.Artifact(func() {
		s.PushState()
		s.Marked(&element{}, "Span", func() {
			s.Artifact(func() { s.Rectangle(0, 0, 1, 1) })
		})
		s.PopState()
	})
	depth := 0
	for _, op := range strings.Split(string(s.Bytes()), "\n") {
		switch op {
		case "BMC", "BDC":
			depth++
		case "EMC":
			depth--
		}
		if depth < 0 {
			t.Fatalf("EMC without BMC or BDC in %q", s.Bytes())
		}
	}
	if depth != 0 {
		t.Fatalf("%d sequences left open in %q", depth, s.Bytes())
	}
}

func TestEmptyStateInArtifactIsRemoved(t *testing.T) {
	s, _ := newTaggedStream()
	s.Artifact(func() {
		s.PushState()
		s.PopState()
	})
	assertContent(t, s, "/Artifact\nBMC\nEMC")
}

func TestClonesShareTags(t *testing.T) {
	s, tags := newTaggedStream()
	s.Marked(&element{}, "Span", func() {})
	group := s.AddGroup(0, 0, 10, 10)
	pattern := s.AddPattern(0, 0, 1, 1, 1, 1, s.CTM())
	if group.Tags() != tags || pattern.Tags() != tags || s.Clone().Tags() != tags {
		t.Fatal("cloned streams do not share the tags of their stream")
	}
	pattern.Artifact(func() { pattern.DrawXObject("x0") })
	group.Marked(&element{}, "Figure", func() {})
	assertContent(t, pattern, "/Artifact\nBMC\n/x0 Do\nEMC")
	assertContent(t, group, "/Figure\n<</MCID 1>>\nBDC\nEMC")
	if tags.Count() != 2 {
		t.Fatalf("Count() = %d, want 2", tags.Count())
	}
}

func TestTakeForgetsMarks(t *testing.T) {
	s, tags := newTaggedStream()
	a, b := &element{"a"}, &element{"b"}
	s.Marked(a, "Span", func() {})
	s.Marked(b, "Span", func() {})
	if m, ok := tags.Take(a); !ok || m != (Mark{"Span", 0}) {
		t.Fatalf("Take(a) = %v, %v", m, ok)
	}
	if _, ok := tags.Take(a); ok {
		t.Fatal("Take(a) found a mark taken before")
	}
	if tags.Len() != 1 || tags.Count() != 2 {
		t.Fatalf("Len() = %d, Count() = %d, want 1 and 2", tags.Len(), tags.Count())
	}
	if _, ok := tags.Lookup(b); !ok {
		t.Fatal("Take(a) forgot b")
	}
}
