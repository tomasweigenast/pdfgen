package pdfgen_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

func TestPDFFormsOption(t *testing.T) {
	out := writeFakePDF(t, fromString(t, `<input>`), pdfgen.Options{PDFForms: true})
	for _, want := range []string{"AcroForm", "/Tx", "/V ()"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
	out = writeFakePDF(t, fromString(t, `<input>`), pdfgen.Options{})
	if bytes.Contains(out, []byte("AcroForm")) {
		t.Error("PDF without forms has an AcroForm")
	}
}

func TestAppearanceMakesFormFields(t *testing.T) {
	tests := []struct {
		css                     string
		withForms, withoutForms bool
	}{
		{"appearance: auto", true, true},
		{"appearance: none", false, false},
		{"", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.css, func(t *testing.T) {
			source := fmt.Sprintf(`<input style="%s">`, tt.css)
			out := writeFakePDF(t, fromString(t, source), pdfgen.Options{PDFForms: true})
			if got := bytes.Contains(out, []byte("AcroForm")); got != tt.withForms {
				t.Errorf("with forms: AcroForm = %v, want %v", got, tt.withForms)
			}
			out = writeFakePDF(t, fromString(t, source), pdfgen.Options{})
			if got := bytes.Contains(out, []byte("AcroForm")); got != tt.withoutForms {
				t.Errorf("without forms: AcroForm = %v, want %v", got, tt.withoutForms)
			}
		})
	}
}

func TestAppearanceOfNonInputMakesNoFormField(t *testing.T) {
	out := writeFakePDF(t, fromString(t, `<div style="appearance: auto">`), pdfgen.Options{PDFForms: true})
	if bytes.Contains(out, []byte("AcroForm")) {
		t.Error("PDF has an AcroForm")
	}
}

func TestPageFormsListTheControls(t *testing.T) {
	doc, err := fromString(t, `
		<style>@page { size: 200px; margin: 0 } body { margin: 0 } input { display: block; width: 50px; height: 10px; border: 0; padding: 0 }</style>
		<input name=outside>
		<form><input type=checkbox name=inside></form>
		<form></form>`).Render(pdfgen.Options{PDFForms: true})
	if err != nil {
		t.Fatal(err)
	}
	forms := doc.Pages[0].Forms
	if len(forms) != 3 {
		t.Fatalf("got %d forms, want 3", len(forms))
	}
	want := [][]pdfgen.FormControl{
		{{Element: "input", Name: "outside", Rect: pdfgen.Rect{0, 0, 50, 10}}},
		{{Element: "input", Type: "checkbox", Name: "inside", Rect: pdfgen.Rect{0, 10, 50, 20}}},
		nil,
	}
	for i, form := range forms {
		if fmt.Sprint(form.Controls) != fmt.Sprint(want[i]) {
			t.Errorf("form %d controls = %v, want %v", i, form.Controls, want[i])
		}
	}
}
