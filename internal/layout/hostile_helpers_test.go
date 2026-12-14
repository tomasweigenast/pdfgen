package layout

import (
	"context"
	"runtime/metrics"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/svg"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// paginateWithin is paginateWithError for documents built to make the
// layout slow: it fails the test when the layout takes longer than limit.
// The limit is far above the time the layout needs once bounded, so that a
// slow machine does not make the test flaky; an unbounded layout takes
// minutes or more.
// configure, when given, changes the context before the layout.
func paginateWithin(t *testing.T, limit time.Duration, source string, configure ...func(*Context)) ([]*boxes.PageBox, error) {
	t.Helper()
	return paginateWithinEnv(t, limit, source, csstest.Environment(), configure...)
}

// paginateWithinEnv is paginateWithin with the given environment.
func paginateWithinEnv(t *testing.T, limit time.Duration, source string, env *cascade.Environment, configure ...func(*Context)) ([]*boxes.PageBox, error) {
	t.Helper()
	return paginateWithinLimits(t, limit, maxTestAllocation, source, env, configure...)
}

// paginateWithinLimits is paginateWithinEnv for a layout that may allocate
// maxAllocation bytes before it fails the test.
func paginateWithinLimits(t *testing.T, limit time.Duration, maxAllocation uint64, source string, env *cascade.Environment, configure ...func(*Context)) ([]*boxes.PageBox, error) {
	t.Helper()
	doc := csstest.Parse(t, source)
	collector := targets.NewCollector()
	styles := csstest.StyleFor(t, doc, cascade.Options{Environment: env, Targets: collector})
	fetcher := urls.NewDefaultFetcher()
	getImage := images.NewGetter(context.Background(), fetcher, nil, images.Options{FontConfig: env.FontConfig})
	builder := &boxes.Builder{
		StyleFor:     styles,
		Targets:      collector,
		CounterStyle: env.CounterStyle,
		GetImage:     getImage,
		InlineSVG:    svg.NewInlineLoader(context.Background(), fetcher, getImage, env.FontConfig, nil, nil),
	}
	root, err := builder.Build(doc)
	if err != nil {
		t.Fatalf("build boxes: %v", err)
	}

	type result struct {
		pages []*boxes.PageBox
		err   error
	}
	done := make(chan result, 1)
	start := time.Now()
	ctx := NewContext(builder)
	for _, f := range configure {
		f(ctx)
	}
	go func() {
		pages, err := LayoutDocument(doc, root, ctx, 0)
		done <- result{pages, err}
	}()
	// The race detector slows the layout down several times.
	limit *= raceSlowdown
	timer := time.NewTimer(limit)
	defer timer.Stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	allocated := allocatedBytes()
	for {
		select {
		case r := <-done:
			t.Logf("layout took %v", time.Since(start).Round(time.Millisecond))
			return r.pages, r.err
		case <-ticker.C:
			if bytes := allocatedBytes() - allocated; bytes > maxAllocation {
				t.Fatalf("layout allocated %d MiB after %v", bytes>>20, time.Since(start).Round(time.Millisecond))
			}
		case <-timer.C:
			// The layout goroutine keeps running until the test binary exits.
			t.Fatalf("layout still running after %v", limit)
			return nil, nil
		}
	}
}

// maxTestAllocation is the memory that paginateWithin lets a layout
// allocate before it fails the test: the documents of these tests are
// small, and a layout that needs more is out of bounds. The count is that of
// the whole process, which holds as the tests of the package do not run in
// parallel: a test that calls t.Parallel must not use paginateWithin.
const maxTestAllocation = 1 << 30

// allocatedBytes returns the memory allocated by the process so far,
// including what was freed since.
func allocatedBytes() uint64 {
	sample := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}
