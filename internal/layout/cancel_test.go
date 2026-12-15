package layout

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// countdown is a context that is canceled once its Err has been asked n
// times, so that a test can cancel a layout after it has started.
type countdown struct {
	context.Context
	n     int
	calls int
}

func (c *countdown) Done() <-chan struct{} { return make(chan struct{}) }

func (c *countdown) Err() error {
	if c.calls++; c.calls > c.n {
		return context.Canceled
	}
	return nil
}

// A canceled layout stops between pages with the error of its context.
func TestLayoutStopsWhenCanceled(t *testing.T) {
	doc := csstest.Parse(t, `<style>@page { size: 100px } p { break-after: page }</style>`+
		strings.Repeat("<p>a</p>", 200))
	env := csstest.Environment()
	collector := targets.NewCollector()
	styles := csstest.StyleFor(t, doc, cascade.Options{Environment: env, Targets: collector})
	builder := &boxes.Builder{StyleFor: styles, Targets: collector, CounterStyle: env.CounterStyle}
	root, err := builder.Build(doc)
	if err != nil {
		t.Fatal(err)
	}
	cancel := &countdown{Context: context.Background(), n: 3}
	ctx := NewContext(builder)
	ctx.Cancel = cancel
	pages, err := LayoutDocument(doc, root, ctx, 0)
	if !errors.Is(err, context.Canceled) || pages != nil {
		t.Fatalf("got %d pages and error %v, want context.Canceled", len(pages), err)
	}
	if cancel.calls > 50 {
		t.Errorf("the layout went on for %d checks after it was canceled", cancel.calls)
	}
}
