package pdf_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

func TestFormFields(t *testing.T) {
	tests := []struct {
		html   string
		fields []string
	}{
		{`<input>`, []string{"/Tx", "/V ()"}},
		{`<input value="">`, []string{"/Tx", "/V ()"}},
		{`<input type="checkbox">`, []string{"/Btn"}},
		{`<input type="radio">`, []string{"/Btn", "/V /Off", "/AS /Off", "/Ff 49152"}},
		{`<input checked type="radio" name="foo" value="value">`, []string{"/Btn", "/T (foo)", "/V /0", "/AS /0"}},
		{`<form><input type="radio" name="foo" value="v0"></form>` +
			`<form><input checked type="radio" name="foo" value="v1"></form>`,
			[]string{"/Btn", "/AS /0", "/V /0", "/AS /Off", "/V /Off"}},
		{`<textarea></textarea>`, []string{"/Tx", "/V ()"}},
		{`<select><option value="a">A</option></select>`, []string{"/Ch", "/Opt"}},
		{`<select>` +
			`<option value="a">A</option>` +
			`<option value="b" selected>B</option>` +
			`</select>`, []string{"/Ch", "/Opt", "/V (b)"}},
		{`<select multiple>` +
			`<option value="a">A</option>` +
			`<option value="b" selected>B</option>` +
			`<option value="c" selected>C</option>` +
			`</select>`, []string{"/Ch", "/Opt", "[(b) (c)]"}},
		{`<form><input name=name>`, []string{"/TU (name)"}},
		{`<form><input name=name id=input>`, []string{"/TU (name)"}},
		{`<form><input name=name placeholder=placeholder>`, []string{"/TU (placeholder)"}},
		{`<form><input placeholder=placeholder title=title>`, []string{"/TU (title)"}},
		{"<form><label for=input>\nLabel\n</label><input id=input>", []string{"/TU (Label)"}},
		{"<form><label>\nLabel\n<input name=name id=input>", []string{"/TU (Label)"}},
		{`<form><label><input name=name> Label </label>`, []string{"/TU (Label)"}},
	}
	for _, tt := range tests {
		t.Run(tt.html, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			out := writePDF(t, tt.html, pdf.Options{Forms: true}, boxtest.WithForms())
			if !bytes.Contains(out, []byte("AcroForm")) {
				t.Error("PDF has no AcroForm")
			}
			for _, field := range tt.fields {
				if !bytes.Contains(out, []byte(field)) {
					t.Errorf("PDF has no %q", field)
				}
			}
		})
	}
}

const allControls = `
	<form action="https://example.com/send">
	  <label>Name <input name=name value=Ada maxlength=20></label>
	  <input type=password name=secret>
	  <input type=file name=upload>
	  <textarea name=notes>Some notes</textarea>
	  <input type=checkbox name=agree checked>
	  <input type=radio name=choice value=a>
	  <input type=radio name=choice value=b checked>
	  <select name=one><option value=x>X</option><option value=y selected>Y</option></select>
	  <select name=many multiple><option value=x selected>X</option><option value=y selected>Y</option></select>
	  <input type=submit>
	</form>`

func TestFormFieldsOfEveryKind(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, allControls, pdf.Options{Forms: true}, boxtest.WithForms())
	for _, want := range []string{
		"/NeedAppearances true",
		"/T (name)/TU (Name)/FT /Tx",
		"/V (Ada)/MaxLen 20",
		"/T (secret)/TU (secret)/FT /Tx",
		"/Ff 8192",
		"/Ff 1048576",
		"/V (Some notes)/Ff 4096",
		"/AS /on",
		"/V /on",
		"/Ff 49152/T (choice)/TU (choice)/V /1",
		"/Opt [(a) (b)]",
		"/Opt [[(x) (X)] [(y) (Y)]]/Ff 131072/V (y)",
		"/Ff 2097152/V [(x) (y)]",
		"/Ff 65536/A <</Type /Action/S /SubmitForm/F (https://example.com/send)",
		"/Flags 12",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}

	// The parser wants a dictionary as the file of a submit action, which
	// may also be a string: the form is checked without its button.
	out = writePDF(t, strings.Replace(allControls, "action=", "data-action=", 1),
		pdf.Options{Forms: true}, boxtest.WithForms())
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	if err := api.Validate(bytes.NewReader(out), conf); err != nil {
		t.Errorf("invalid PDF: %v", err)
	}
}

func TestFormFontIsEmbeddedWhole(t *testing.T) {
	testutil.AssertNoLogs(t)
	// The text of the first page uses the font before the field does.
	out := writePDF(t, `<p style="break-after: page">a</p><input value=b>`,
		pdf.Options{Forms: true}, boxtest.WithForms())
	da := regexp.MustCompile(`/DA \(.*?/([A-Z]{6}) [0-9.]+ Tf\)`).FindSubmatch(out)
	if da == nil {
		t.Fatal("field has no font in its default appearance")
	}
	widths := regexp.MustCompile(`/BaseFont /` + string(da[1]) + `\+[^/]*/(?s:.*?)/W \[(.*?)\]\]?`).FindSubmatch(out)
	if widths == nil {
		t.Fatal("PDF has no widths for the font of the field")
	}
	// Whole fonts give the widths of their glyphs from the first one.
	if !bytes.HasPrefix(widths[1], []byte("0 [")) {
		t.Errorf("widths = %.40q, want every glyph from 0", widths[1])
	}
}

func TestNoFormWithoutControls(t *testing.T) {
	out := writePDF(t, `<p>a</p>`, pdf.Options{Forms: true}, boxtest.WithForms())
	if bytes.Contains(out, []byte("AcroForm")) {
		t.Error("PDF has an AcroForm")
	}
}
