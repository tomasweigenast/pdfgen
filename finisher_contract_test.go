package pdfgen_test

import (
	"bytes"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

// A finisher can add literal and hexadecimal strings, and write a copy of
// the file with WriteOptions.
func TestFinisherStringsAndCopy(t *testing.T) {
	var copied bytes.Buffer
	finisher := func(_ *pdfgen.Document, pdf *pdfwriter.PDF) error {
		pdf.Info().Set("Lit", pdfwriter.Literal([]byte("a(b)")))
		pdf.Info().Set("Hex", pdfwriter.Hex([]byte{0xab, 0x01}))
		return pdf.Write(&copied, pdfwriter.WriteOptions{Version: "1.4"})
	}
	out := render(t, fromString(t, "<p>a"), pdfgen.Options{UncompressedPDF: true, Finisher: finisher})
	for _, want := range []string{`/Lit (a\(b\))`, "/Hex <ab01>"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("the PDF has no %q", want)
		}
	}
	if !bytes.HasPrefix(copied.Bytes(), []byte("%PDF-1.4")) {
		t.Errorf("the copy starts with %.10q", copied.Bytes())
	}
}

// The finisher runs once per writing, with a PDF file of its own, and may
// call the methods of the document.
func TestFinisherOncePerWriting(t *testing.T) {
	doc, err := fromString(t, `<h1>a</h1>`).Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	seen := map[*pdfwriter.PDF]int{}
	opts := pdfgen.Options{Finisher: func(d *pdfgen.Document, pdf *pdfwriter.PDF) error {
		_ = d.Outline(pdfgen.OutlineOptions{Scale: 1})
		mu.Lock()
		defer mu.Unlock()
		seen[pdf]++
		return nil
	}}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out bytes.Buffer
			if err := doc.WritePDF(&out, opts); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if len(seen) != 4 {
		t.Fatalf("%d PDF files for 4 writings", len(seen))
	}
	for _, n := range seen {
		if n != 1 {
			t.Errorf("a PDF file was finished %d times", n)
		}
	}
}
