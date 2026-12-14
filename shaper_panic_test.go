package pdfgen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

// panicOnRun shapes with the shaper of the build, except for the runs whose
// text contains the poison, which make it panic as a shaper bug would.
type panicOnRun struct {
	shape.Shaper
	poison string
}

func (p panicOnRun) Shape(r shape.Run) []shape.Glyph {
	if r.Start < r.End && r.End <= len(r.Text) && strings.Contains(string(r.Text[r.Start:r.End]), p.poison) {
		panic("shaper bug on " + p.poison)
	}
	return p.Shaper.Shape(r)
}

// The panic is injected below the page builder because Render offers no way
// to give it a shaper of the caller: it resolves one from Options.Shaper. So
// the test covers the guard, the layout and the writing, not the line of
// Render that passes its shaper on. TestRenderWiresTheShaperOption covers that
// line with the healthy shapers through the public Render.
//
// A shaper that panics on one run does not stop the rendering: that run is
// laid out as .notdef glyphs, the other text is shaped and drawn, and the
// PDF file stays valid.
func TestRenderSurvivesAShaperPanicOnOneRun(t *testing.T) {
	path := testutil.PopplerPdftotext(t)
	testutil.RequireGhostscript(t)
	logs := testutil.CaptureLogs(t)

	base, err := linebreak.ResolveShaper(linebreak.ShaperAuto)
	if err != nil {
		t.Fatal(err)
	}
	doc := boxtest.FakeHTML(t, `<style>@page { size: 300px 200px }</style>
		<p>First healthy paragraph</p>
		<p>XQXQX poisoned run</p>
		<p>Last healthy paragraph</p>`)
	doc.Builder.Shaper = panicOnRun{Shaper: base, poison: "XQXQX"}
	pages := doc.RenderPages(t)
	rendered := newDocument(pdf.NewDocument(pages, doc.HTML.Metadata(nil)))

	var out bytes.Buffer
	if err := rendered.WritePDF(&out, Options{UncompressedPDF: true}); err != nil {
		t.Fatalf("WritePDF: %v", err)
	}
	file := filepath.Join(t.TempDir(), "panic.pdf")
	if err := os.WriteFile(file, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	// The other text survives.
	text, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
	if err != nil {
		t.Fatalf("pdftotext: %v\n%s", err, text)
	}
	got := string(text)
	for _, want := range []string{"First healthy paragraph", "Last healthy paragraph"} {
		if !strings.Contains(got, want) {
			t.Errorf("extracted text %q lacks %q", got, want)
		}
	}
	if strings.Contains(got, "XQXQX") {
		t.Errorf("extracted text %q has the text of the run that failed to shape", got)
	}

	// The file is valid: Ghostscript rasterizes it without complaint.
	testutil.RasterizePDF(t, out.Bytes(), 1)

	// The failing run is reported. Today each character of it also warns
	// about its missing glyph, so the number of warnings grows with the run;
	// only the least that must hold is asserted.
	//
	// Handoff to M15.22: once the warnings of one run are given as one, this
	// must become exactly one warning for the shaper and none per character
	// (len(warnings) == 1).
	warnings := logs.Warnings()
	if len(warnings) < 1 {
		t.Fatal("no warning for the failed run")
	}
	shaperWarnings := 0
	for _, w := range warnings {
		if strings.Contains(w, "shaper bug on XQXQX") {
			shaperWarnings++
		}
	}
	if shaperWarnings != 1 {
		t.Errorf("%d warnings name the shaper failure, want 1:\n%s", shaperWarnings, strings.Join(warnings, "\n"))
	}
	t.Logf("%d warnings:\n%s", len(warnings), strings.Join(warnings, "\n"))
}

// Render lays out and writes the document with the shaper that Options.Shaper
// names: a document with text renders and extracts with each shaper this
// build has, and an unavailable or unknown name is an input error.
func TestRenderWiresTheShaperOption(t *testing.T) {
	path := testutil.PopplerPdftotext(t)
	names := []Shaper{ShaperAuto, ShaperGoText}
	if harfbuzz.Available() {
		names = append(names, ShaperHarfBuzz)
	}
	for _, name := range names {
		t.Run("shaper="+string(name), func(t *testing.T) {
			h, err := HTMLFromString(`<style>@page { size: 300px 200px }</style><p>Wired text</p>`)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := h.Render(Options{Shaper: name})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := doc.WritePDF(&out, Options{UncompressedPDF: true}); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(t.TempDir(), "wired.pdf")
			if err := os.WriteFile(file, out.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			text, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
			if err != nil {
				t.Fatalf("pdftotext: %v\n%s", err, text)
			}
			if !strings.Contains(string(text), "Wired text") {
				t.Errorf("extracted text %q lacks the text", text)
			}
		})
	}
	h, err := HTMLFromString("<p>x</p>")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Render(Options{Shaper: "nonsense"}); err == nil {
		t.Error("an unknown shaper name rendered")
	}
}
