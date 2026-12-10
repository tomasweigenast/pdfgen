package stream_test

import (
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// preparedImage records how many images are prepared at the same time.
type preparedImage struct {
	testImage
	gauge *gauge
}

type gauge struct {
	mu        sync.Mutex
	now, peak int
	prepared  int
}

func (i *preparedImage) Prepare(*slog.Logger, float64) error {
	g := i.gauge
	g.mu.Lock()
	g.now++
	g.peak = max(g.peak, g.now)
	g.prepared++
	g.mu.Unlock()
	time.Sleep(2 * time.Millisecond)
	g.mu.Lock()
	g.now--
	g.mu.Unlock()
	return nil
}

func TestImagesArePreparedFewAtATime(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(32))
	g := &gauge{}
	res := stream.NewResources(nil)
	page := stream.New(res, stream.Options{})
	const count = 40
	for i := range count {
		page.AddImage(&preparedImage{testImage: testImage{id: fmt.Sprint(i)}, gauge: g}, false, 1)
	}
	pdf := writer.New()
	if err := res.Embed(pdf, pdf.Reserve()); err != nil {
		t.Fatal(err)
	}
	if g.prepared != count {
		t.Errorf("%d images prepared, want %d", g.prepared, count)
	}
	// Each image being prepared holds its pixels and compression buffers,
	// whatever the number of processors.
	if g.peak > 4 {
		t.Errorf("%d images prepared at the same time, want at most 4", g.peak)
	}
	if g.peak < 2 {
		t.Errorf("images prepared one at a time")
	}
}

// Preparing returns only when every image is prepared, so none of its
// goroutines outlives the embedding.
func TestPreparingLeavesNoGoroutines(t *testing.T) {
	g := &gauge{}
	res := stream.NewResources(nil)
	page := stream.New(res, stream.Options{})
	for i := range 20 {
		page.AddImage(&preparedImage{testImage: testImage{id: fmt.Sprint(i)}, gauge: g}, false, 1)
	}
	before := runtime.NumGoroutine()
	pdf := writer.New()
	if err := res.Embed(pdf, pdf.Reserve()); err != nil {
		t.Fatal(err)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("%d goroutines after Embed, %d before", after, before)
	}
}

// panickingImage panics while it is prepared, and while it is embedded too,
// as an image whose decoding fails that way does.
type panickingImage struct{ testImage }

func (*panickingImage) Prepare(*slog.Logger, float64) error { panic("prepare failed") }

func (*panickingImage) Embed(*slog.Logger, *writer.PDF, bool, float64) (writer.Ref, error) {
	panic("embed failed")
}

// A panic while an image is prepared in parallel reaches the goroutine that
// embeds the images, where the caller can recover from it, instead of ending
// the program.
func TestPanicWhilePreparingReachesTheCaller(t *testing.T) {
	res := stream.NewResources(nil)
	page := stream.New(res, stream.Options{})
	page.AddImage(&panickingImage{testImage{id: "p"}}, false, 1)
	page.AddImage(&testImage{id: "ok"}, false, 1)
	defer func() {
		if r := recover(); r != "embed failed" {
			t.Errorf("recovered %v, want the panic of Embed", r)
		}
	}()
	pdf := writer.New()
	_ = res.Embed(pdf, pdf.Reserve())
	t.Error("embedding did not panic")
}
