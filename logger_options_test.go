package pdfgen_test

import (
	"bytes"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// lockedBuffer is a bytes.Buffer safe for the goroutines of one rendering.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func renderAndWriteWithLogger(t *testing.T, name string, l *slog.Logger) error {
	t.Helper()
	source := `<style>@page { size: ` + name + `-size } p { color: ` + name + `-color }</style>
<p style="width: ` + name + `-width">text</p>
<img src="file:///nonexistent/` + name + `-image.png">
<svg width="10" height="10"><rect fill="` + name + `-fill" width="5" height="5"/></svg>`
	h, err := pdfgen.HTMLFromString(source)
	if err != nil {
		return err
	}
	doc, err := h.Render(pdfgen.Options{Logger: l})
	if err != nil {
		return err
	}
	return doc.WritePDF(io.Discard, pdfgen.Options{
		Attachments: []*pdfgen.Attachment{pdfgen.AttachmentFromURL("file:///nonexistent/" + name + "-attachment")},
	})
}

func TestOptionsLoggerSeparatesConcurrentRenderings(t *testing.T) {
	pdfgen.RestoreLogger(t)
	var global lockedBuffer
	pdfgen.SetLogger(slog.New(slog.NewTextHandler(&global, nil)))

	names := []string{"alpha", "beta"}
	const rounds = 4
	bufs := make([]*lockedBuffer, len(names))
	var wg sync.WaitGroup
	errs := make(chan error, len(names)*rounds)
	for i, name := range names {
		bufs[i] = &lockedBuffer{}
		l := slog.New(slog.NewTextHandler(bufs[i], nil))
		for range rounds {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs <- renderAndWriteWithLogger(t, name, l)
			}()
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	for i, name := range names {
		out := bufs[i].String()
		for _, want := range []string{"-size", "-color", "-width", "-image.png", "-attachment"} {
			if !strings.Contains(out, name+want) {
				t.Errorf("logger of %s misses the warning about %s%s:\n%s", name, name, want, out)
			}
		}
		for _, other := range names {
			if other != name && strings.Contains(out, other) {
				t.Errorf("logger of %s received messages of %s:\n%s", name, other, out)
			}
		}
	}
	if out := global.String(); out != "" {
		t.Errorf("the global logger received the messages of renderings with their own logger:\n%s", out)
	}
}

func TestOptionsLoggerNilUsesGlobalLogger(t *testing.T) {
	pdfgen.RestoreLogger(t)
	var global lockedBuffer
	pdfgen.SetLogger(slog.New(slog.NewTextHandler(&global, nil)))
	if err := renderAndWriteWithLogger(t, "gamma", nil); err != nil {
		t.Fatal(err)
	}
	out := global.String()
	for _, want := range []string{"gamma-color", "gamma-attachment"} {
		if !strings.Contains(out, want) {
			t.Errorf("global logger misses %q:\n%s", want, out)
		}
	}
}

func TestOptionsLoggerOfWritingOverridesRendering(t *testing.T) {
	pdfgen.RestoreLogger(t)
	var renderBuf, writeBuf lockedBuffer
	h := fromString(t, `<p>text</p>`)
	doc, err := h.Render(pdfgen.Options{Logger: slog.New(slog.NewTextHandler(&renderBuf, nil))})
	if err != nil {
		t.Fatal(err)
	}
	err = doc.WritePDF(io.Discard, pdfgen.Options{
		Logger:      slog.New(slog.NewTextHandler(&writeBuf, nil)),
		Attachments: []*pdfgen.Attachment{pdfgen.AttachmentFromURL("file:///nonexistent/delta-attachment")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(writeBuf.String(), "delta-attachment") {
		t.Errorf("logger of the writing misses the attachment error:\n%s", writeBuf.String())
	}
	if renderBuf.String() != "" {
		t.Errorf("logger of the rendering received %q", renderBuf.String())
	}
}
