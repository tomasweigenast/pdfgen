package pdfgen_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

func renderWithWarning(t *testing.T) {
	t.Helper()
	h := fromString(t, `<p style="color: not-a-color">`)
	if _, err := h.Render(pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
}

func TestSetLoggerReceivesWarnings(t *testing.T) {
	pdfgen.RestoreLogger(t)
	var buf bytes.Buffer
	pdfgen.SetLogger(slog.New(slog.NewTextHandler(&buf, nil)))
	renderWithWarning(t)
	if out := buf.String(); !strings.Contains(out, "level=WARN") || !strings.Contains(out, "not-a-color") {
		t.Errorf("logger received %q, want the warning about the color", out)
	}

	// A nil logger discards everything.
	buf.Reset()
	pdfgen.SetLogger(nil)
	renderWithWarning(t)
	if buf.Len() != 0 {
		t.Errorf("the previous logger received %q", buf.String())
	}
}
