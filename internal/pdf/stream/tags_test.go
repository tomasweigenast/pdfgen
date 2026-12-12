package stream

import (
	"slices"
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
	}{{a, Mark{"Span", 0, nil}}, {b, Mark{"Figure", 1, nil}}, {c, Mark{"Span", 2, nil}}} {
		if got := tags.Lookup(want.el); len(got) != 1 || got[0] != want.mark {
			t.Errorf("Lookup(%s) = %v, want [%v]", want.el.name, got, want.mark)
		}
	}
	if got := tags.Lookup(&element{"a"}); got != nil {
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
	if m := tags.Take(a); len(m) != 1 || m[0] != (Mark{"Span", 0, nil}) {
		t.Fatalf("Take(a) = %v", m)
	}
	if m := tags.Take(a); m != nil {
		t.Fatalf("Take(a) = %v for a mark taken before", m)
	}
	if tags.Len() != 1 || tags.Count() != 2 {
		t.Fatalf("Len() = %d, Count() = %d, want 1 and 2", tags.Len(), tags.Count())
	}
	if tags.Lookup(b) == nil {
		t.Fatal("Take(a) forgot b")
	}
}

func TestElementMarkedTwiceKeepsBothSequences(t *testing.T) {
	s, tags := newTaggedStream()
	a, b := &element{"a"}, &element{"b"}
	s.Marked(a, "Span", func() {})
	s.Marked(b, "Figure", func() {})
	s.Marked(a, "Span", func() {})
	if got, want := tags.Lookup(a), []Mark{{"Span", 0, nil}, {"Span", 2, nil}}; !slices.Equal(got, want) {
		t.Fatalf("Lookup(a) = %v, want %v", got, want)
	}
	if tags.Len() != 3 {
		t.Fatalf("Len() = %d, want 3", tags.Len())
	}
	if got := tags.Take(a); len(got) != 2 || tags.Len() != 1 {
		t.Fatalf("Take(a) = %v, Len() = %d; want 2 marks and 1 left", got, tags.Len())
	}
}

func TestElementsThatAreNotPointersAreArtifacts(t *testing.T) {
	s, tags := newTaggedStream()
	var nilElement *element
	for _, el := range []any{nil, nilElement, []int{1}, struct{ s []int }{}, element{"a"}} {
		s.Marked(el, "Span", func() { s.EndPath() })
		if got := tags.Lookup(el); got != nil {
			t.Errorf("Lookup(%#v) = %v", el, got)
		}
		if got := tags.Take(el); got != nil {
			t.Errorf("Take(%#v) = %v", el, got)
		}
	}
	if tags.Count() != 0 || tags.Len() != 0 {
		t.Fatalf("Count() = %d, Len() = %d, want 0 and 0", tags.Count(), tags.Len())
	}
	assertContent(t, s, strings.TrimSuffix(strings.Repeat("/Artifact\nBMC\nn\nEMC\n", 5), "\n"))
}
