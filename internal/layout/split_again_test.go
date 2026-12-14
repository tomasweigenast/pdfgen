package layout_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// renderPDF lays source out and writes it as a PDF. With again, every line
// split and text measure is worked out again instead of being reused.
func renderPDF(t *testing.T, source, baseURL string, again bool) []byte {
	t.Helper()
	d := boxtest.FakeHTML(t, source, boxtest.WithBaseURL(baseURL))
	root := d.Build(t)
	ctx := layout.NewContext(d.Builder)
	if again {
		layout.SplitAgain(ctx)
	}
	pages, err := layout.LayoutDocument(d.HTML, root, ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := pdf.NewDocument(pages, d.HTML.Metadata(nil)).WritePDF(&out, pdf.Options{}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// Reusing the splits of lines laid out again, and the measures of texts
// measured again, gives the same PDF as working each of them out again.
// Working them out again is how lines were laid out before they were reused,
// so this compares the PDF with the one the uncached path gives.
func TestReusedLineSplitsGiveTheSamePDF(t *testing.T) {
	root := testutil.ModuleRoot(t)
	documents := map[string]string{
		"columns": `<style>@page { size: 300px 400px } body { font: 10px/1.3 testfont }
			div { columns: 3; column-gap: 10px } h2 { column-span: all }
			.avoid { break-inside: avoid } p { hyphens: auto; margin: 0 0 4px }</style>
			<div><h2>Title</h2>` + repeat(`<p>abc def ghij klmno pq rstu vwx yz abcd efg hij klm nop qrs tuv</p>
			<div class=avoid><p>abc defg hij klmnop qrst</p><p>uv wxyz ab cdef</p></div>`, 30) + `</div>`,
		"shrink to fit": `<style>body { font: 10px testfont } .f { float: left; width: auto }
			.ib { display: inline-block } table { width: auto } td { border: 1px solid }</style>` +
			repeat(`<div class=f><span class=ib>abc def <b>ghi</b> jkl</span> mno</div>
			<table><tr><td>ab cd ef</td><td>ghij klm</td></tr></table>
			<p style="text-align: justify">ab cd ef gh ij kl mn op qr st uv wx yz ab cd ef gh</p>`, 20),
	}
	for _, name := range []string{"bench/layout.html", "bench/table.html", "samples/report/report.html", "samples/letter/letter.html"} {
		path := filepath.Join(root, "testdata", name)
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		documents[name] = string(source)
	}
	for name, source := range documents {
		t.Run(name, func(t *testing.T) {
			baseURL := urls.PathToURL(filepath.Join(root, "testdata", filepath.Dir(name)) + string(filepath.Separator))
			reused, again := renderPDF(t, source, baseURL, false), renderPDF(t, source, baseURL, true)
			if !bytes.Equal(withoutClock(reused), withoutClock(again)) {
				t.Fatalf("reusing splits changes the PDF: %d bytes, %d when split again", len(reused), len(again))
			}
			if strings.Contains(source, `src="chart.svg"`) {
				// The chart must load: without it the comparison would not cover images.
				missing := renderPDF(t, strings.ReplaceAll(source, `src="chart.svg"`, `src="missing.svg"`), baseURL, false)
				if bytes.Equal(reused, missing) {
					t.Fatal("chart.svg was not loaded from the base URL")
				}
			}
		})
	}
}

// clockBytes matches what depends on when a PDF is written: the dates of
// attached files, which are taken from the clock, and the document ID,
// computed over the whole file.
var clockBytes = regexp.MustCompile(`\(D:\d{14}Z\)|/ID \[\([0-9a-f]+\) \([0-9a-f]+\)\]`)

// withoutClock returns pdf with the bytes that depend on the clock blanked,
// so that two renders a second apart compare equal.
func withoutClock(pdf []byte) []byte {
	return clockBytes.ReplaceAllFunc(pdf, func(b []byte) []byte { return bytes.Repeat([]byte{'x'}, len(b)) })
}

func repeat(s string, n int) string { return string(bytes.Repeat([]byte(s), n)) }
