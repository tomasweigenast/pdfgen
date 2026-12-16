package pdfgen_test

import (
	"errors"
	"io"
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// Every invalid option is reported as an *InputError naming the option.
func TestInvalidOptionsAreInputErrors(t *testing.T) {
	h := fromString(t, "<p>a")
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		option string
		opts   pdfgen.Options
		render bool
	}{
		{"PDFVariant", pdfgen.Options{PDFVariant: "pdf/z"}, true},
		{"PDFVariant", pdfgen.Options{PDFVariant: "pdf/z"}, false},
		{"Shaper", pdfgen.Options{Shaper: "other"}, true},
		{"DPI", pdfgen.Options{DPI: -1}, true},
		{"Stylesheets", pdfgen.Options{Stylesheets: []*pdfgen.CSS{nil}}, true},
		{"Attachments", pdfgen.Options{Attachments: []*pdfgen.Attachment{nil}}, false},
		{"Zoom", pdfgen.Options{Zoom: -1}, false},
		{"Zoom", pdfgen.Options{Zoom: math.NaN()}, false},
		{"PDFVersion", pdfgen.Options{PDFVersion: "seven"}, false},
	}
	for _, tt := range tests {
		var err error
		if tt.render {
			_, err = h.Render(tt.opts)
		} else {
			err = doc.WritePDF(io.Discard, tt.opts)
		}
		var ie *pdfgen.InputError
		if !errors.As(err, &ie) || ie.Option != tt.option || ie.Message == "" {
			t.Errorf("%s (render %v): error %#v, want an *InputError for the option", tt.option, tt.render, err)
		}
	}
	var ie *pdfgen.InputError
	if err := doc.WritePDF(nil, pdfgen.Options{}); !errors.As(err, &ie) || ie.Option != "" {
		t.Errorf("nil writer: error %#v, want an *InputError", err)
	}
}

// Values that were not made by the functions of the package are reported
// with ErrUninitialized.
func TestUninitializedValues(t *testing.T) {
	h := fromString(t, "<p>a")
	errs := map[string]error{}
	_, errs["HTML"] = new(pdfgen.HTML).Render(pdfgen.Options{})
	_, errs["FontConfiguration"] = h.Render(pdfgen.Options{FontConfig: &pdfgen.FontConfiguration{}})
	errs["Document"] = new(pdfgen.Document).WritePDF(io.Discard, pdfgen.Options{})
	for name, err := range errs {
		if !errors.Is(err, pdfgen.ErrUninitialized) {
			t.Errorf("%s: error %v, want one matching ErrUninitialized", name, err)
		}
	}
}
