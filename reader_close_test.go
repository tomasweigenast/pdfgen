package pdfgen_test

import (
	"io"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// closeRecorder is a reader that records whether it was closed.
type closeRecorder struct {
	io.Reader
	closed bool
}

func (r *closeRecorder) Close() error {
	r.closed = true
	return nil
}

// A function that takes an io.Reader leaves closing it to its caller.
func TestReadersAreNotClosed(t *testing.T) {
	css := &closeRecorder{Reader: strings.NewReader("p { color: red }")}
	stylesheet, err := pdfgen.CSSFromReader(css)
	if err != nil {
		t.Fatal(err)
	}
	attachment := &closeRecorder{Reader: strings.NewReader("data")}
	html := &closeRecorder{Reader: strings.NewReader("<p>x")}
	doc, err := pdfgen.HTMLFromReader(html)
	if err != nil {
		t.Fatal(err)
	}
	err = doc.WritePDF(io.Discard, pdfgen.Options{
		Stylesheets: []*pdfgen.CSS{stylesheet},
		Attachments: []*pdfgen.Attachment{pdfgen.AttachmentFromReader(attachment)},
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]*closeRecorder{"CSSFromReader": css, "HTMLFromReader": html, "AttachmentFromReader": attachment} {
		if r.closed {
			t.Errorf("%s closed its reader", name)
		}
	}
}
