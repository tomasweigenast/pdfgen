package stream

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/matrix"
)

// The budget of drawn nodes is one per document: the form XObjects and
// patterns made from a page share it with the page, and running out of it
// is reported once.
func TestDrawBudgetIsSharedByTheDocument(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	res := NewResources(nil)
	page := New(res, Options{Logger: logger})
	group := page.AddGroup(0, 0, 1, 1)
	pattern := group.AddPattern(0, 0, 1, 1, 1, 1, matrix.Identity)
	other := New(res, Options{Logger: logger})

	if !page.ChargeNodes(MaxDrawnNodes / 2) {
		t.Fatal("half the budget refused")
	}
	if !pattern.ChargeNodes(MaxDrawnNodes / 2) {
		t.Fatal("second half of the budget refused")
	}
	if !other.NodesLeft() {
		t.Fatal("budget exhausted before going over it")
	}
	if group.ChargeNodes(1) {
		t.Fatal("node over the budget accepted")
	}
	for _, s := range []*Stream{page, group, pattern, other} {
		if s.NodesLeft() {
			t.Error("a stream of the document still has nodes left")
		}
		if s.ChargeNodes(0) {
			t.Error("an exhausted budget accepts nodes")
		}
	}
	if n := strings.Count(logs.String(), "left out"); n != 1 {
		t.Errorf("budget exhaustion reported %d times, want 1:\n%s", n, &logs)
	}

	if !New(NewResources(nil), Options{}).ChargeNodes(MaxDrawnNodes) {
		t.Error("the budget of another document is not its own")
	}
}

// A huge charge cannot overflow the counter into an accepted one.
func TestDrawBudgetHugeCharge(t *testing.T) {
	s := New(nil, Options{Logger: slog.New(slog.DiscardHandler)})
	if !s.ChargeNodes(10) {
		t.Fatal("small charge refused")
	}
	if s.ChargeNodes(int(^uint(0) >> 1)) {
		t.Fatal("huge charge accepted")
	}
	if s.NodesLeft() {
		t.Fatal("nodes left after a refused charge")
	}
}

// Color glyph documents are built once per document whatever the number of
// occurrences, charged to the budget by size, and no longer built once the
// budget is exhausted.
func TestGlyphDocumentsBuiltOncePerDocument(t *testing.T) {
	res := NewResources(nil)
	page := New(res, Options{Logger: slog.New(slog.DiscardHandler)})
	other := page.AddGroup(0, 0, 1, 1)
	builds := 0
	doc := bytes.Repeat([]byte("x"), 64*1000)
	build := func() ([]byte, bool) { builds++; return doc, true }
	for range 1000 {
		for _, s := range []*Stream{page, other} {
			if got, ok := s.glyphDocument("f1", build); !ok || len(got) != len(doc) {
				t.Fatal("glyph document lost")
			}
		}
	}
	if builds != 1 {
		t.Fatalf("document built %d times, want 1", builds)
	}
	if res.drawBudget().nodes != 1000 {
		t.Fatalf("document charged %d nodes, want 1000", res.drawBudget().nodes)
	}

	res.drawBudget().nodes = MaxDrawnNodes - 10
	if _, ok := page.glyphDocument("f2", build); ok {
		t.Fatal("document over the budget kept")
	}
	if _, ok := page.glyphDocument("f3", build); ok || builds != 2 {
		t.Fatalf("document built after the budget ran out (%d builds)", builds)
	}
	if _, ok := page.glyphDocument("f1", build); !ok {
		t.Fatal("document built before the budget ran out lost")
	}
}

// WarnOnce logs a degraded feature once per document: the streams of its
// pages, forms and patterns share the warnings, and other documents have
// their own.
func TestWarnOnceLogsOncePerDocument(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	res := NewResources(nil)
	page := New(res, Options{Logger: logger})
	group := page.AddGroup(0, 0, 1, 1)

	page.WarnOnce("key", "first %s", "one")
	page.WarnOnce("key", "second")
	group.WarnOnce("key", "third")
	page.WarnOnce("other", "another key")
	New(NewResources(nil), Options{Logger: logger}).WarnOnce("key", "another document")

	out := logs.String()
	for _, want := range []string{"first one", "another key", "another document"} {
		if n := strings.Count(out, want); n != 1 {
			t.Errorf("%q logged %d times, want 1:\n%s", want, n, out)
		}
	}
	for _, unwanted := range []string{"second", "third"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%q logged after its key was given:\n%s", unwanted, out)
		}
	}
}

// The streams of the pages, forms and patterns of a document share whether
// the standard of the document forbids transparency.
func TestNoTransparencyReachesChildResources(t *testing.T) {
	res := NewResources(nil)
	res.NoTransparency = true
	page := New(res, Options{})
	group := page.AddGroup(0, 0, 1, 1)
	pattern := group.AddPattern(0, 0, 1, 1, 1, 1, matrix.Identity)
	for name, s := range map[string]*Stream{"page": page, "group": group, "pattern": pattern} {
		if !s.NoTransparency() {
			t.Errorf("%s does not inherit NoTransparency", name)
		}
	}
	if New(NewResources(nil), Options{}).NoTransparency() {
		t.Error("another document forbids transparency")
	}
	if New(nil, Options{}).NoTransparency() {
		t.Error("a stream without resources forbids transparency")
	}
}
