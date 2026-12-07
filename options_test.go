package pdfgen_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

func TestFinisherAddsObjects(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc, err := fromString(t, `<p>`).Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	opts := pdfgen.Options{UncompressedPDF: true, Finisher: func(d *pdfgen.Document, pdf *pdfwriter.PDF) error {
		calls++
		if d != doc {
			t.Error("the finisher receives another document")
		}
		note := pdf.Add(pdfwriter.NewDict("Type", pdfwriter.Name("Note"), "Text", pdfwriter.Text("finished")))
		pdf.Catalog().Set("Note", note)
		return nil
	}}
	var out bytes.Buffer
	if err := doc.WritePDF(&out, opts); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("the finisher was called %d times", calls)
	}
	parsePDF(t, out.Bytes())
	for _, want := range []string{"/Type /Note", "/Text (finished)", "/Note "} {
		if !bytes.Contains(out.Bytes(), []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
}

func TestFinisherErrorStopsWriting(t *testing.T) {
	h := fromString(t, `<p>`)
	errFinisher := errors.New("finisher failed")
	opts := pdfgen.Options{Finisher: func(*pdfgen.Document, *pdfwriter.PDF) error { return errFinisher }}

	var out bytes.Buffer
	if err := h.WritePDF(&out, opts); !errors.Is(err, errFinisher) {
		t.Errorf("WritePDF error = %v, want the error of the finisher", err)
	}
	if out.Len() != 0 {
		t.Errorf("WritePDF wrote %d bytes", out.Len())
	}

	path := filepath.Join(t.TempDir(), "out.pdf")
	if err := h.WriteFile(path, opts); !errors.Is(err, errFinisher) {
		t.Errorf("WriteFile error = %v, want the error of the finisher", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a failed WriteFile left %s behind", path)
	}
}
