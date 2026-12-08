package stream

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

func writeDocument(t *testing.T, p *writer.PDF) string {
	t.Helper()
	var buf bytes.Buffer
	if err := p.Write(&buf, writer.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// Resource entries that are not streams or images are kept as they are, and
// dictionaries become objects of their own.
func TestEmbedKeepsPlainResources(t *testing.T) {
	res := NewResources(nil)
	res.xObject.set("ref", writer.Ref{Num: 7})
	res.xObject.set("dict", writer.NewDict("Marker", writer.Name("Dict")))
	res.xObject.set("odd", 42) // not a PDF object: nothing to write
	pdf := writer.New()
	ref := pdf.Reserve()
	if err := res.Embed(pdf, ref); err != nil {
		t.Fatal(err)
	}
	out := writeDocument(t, pdf)
	for _, want := range []string{"/ref 7 0 R", "/odd null", "/Marker /Dict"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "/dict <<") {
		t.Errorf("a dictionary resource is written inline:\n%s", out)
	}
}

func TestSetBBoxReplacesTheBox(t *testing.T) {
	res := NewResources(nil)
	s := New(res, Options{})
	g := s.AddGroup(0, 0, 10, 10)
	g.SetBBox(1, 2, 3, 4)
	pdf := writer.New()
	if err := res.Embed(pdf, pdf.Reserve()); err != nil {
		t.Fatal(err)
	}
	out := writeDocument(t, pdf)
	if !strings.Contains(out, "/BBox [1 2 3 4]") || strings.Contains(out, "/BBox [0 0 10 10]") {
		t.Errorf("box not replaced:\n%s", out)
	}
}

func TestStreamAccessors(t *testing.T) {
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	s := New(NewResources(nil), Options{Logger: log})
	if s.Logger() != log {
		t.Error("Logger does not return the logger of the options")
	}
	if s.Len() != 0 {
		t.Errorf("Len = %d for an empty stream", s.Len())
	}
	s.Rectangle(0, 0, 1, 1)
	s.Fill(false)
	if s.Len() != 2 {
		t.Errorf("Len = %d, want 2", s.Len())
	}
	for in, want := range map[string]string{"": "", "alpha": "Alpha", "LUMINOSITY": "Luminosity"} {
		if got := capitalize(in); got != want {
			t.Errorf("capitalize(%q) = %q, want %q", in, got, want)
		}
	}
}

// The group of a soft mask is written once, as the object the state refers to.
func TestAlphaStateWritesItsGroupOnce(t *testing.T) {
	res := NewResources(nil)
	s := New(res, Options{})
	g := s.SetAlphaState(0, 0, 5, 5, "alpha")
	g.Rectangle(0, 0, 5, 5)
	g.Fill(false)
	pdf := writer.New()
	if err := res.Embed(pdf, pdf.Reserve()); err != nil {
		t.Fatal(err)
	}
	out := writeDocument(t, pdf)
	if n := strings.Count(out, "/Subtype /Form"); n != 1 {
		t.Errorf("%d form XObjects, want 1:\n%s", n, out)
	}
	if !strings.Contains(out, "/S /Alpha") {
		t.Errorf("mask mode missing:\n%s", out)
	}
}
