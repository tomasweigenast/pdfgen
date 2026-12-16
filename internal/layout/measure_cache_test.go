package layout_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// renderMeasured lays source out and writes it as a PDF, with or without the
// measure cache, and returns the PDF and the largest sizes of the cache.
func renderMeasured(t *testing.T, source, baseURL string, cached bool) ([]byte, *layout.MeasureCacheSizes) {
	t.Helper()
	d := boxtest.FakeHTML(t, source, boxtest.WithBaseURL(baseURL))
	root := d.Build(t)
	ctx := layout.NewContext(d.Builder)
	if !cached {
		layout.WithoutMeasureCache(ctx)
	}
	sizes := layout.WatchMeasureCache(ctx)
	pages, err := layout.LayoutDocument(d.HTML, root, ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := pdf.NewDocument(pages, d.HTML.Metadata(nil)).WritePDF(&out, pdf.Options{}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), sizes
}

// card is a flex column like the cards of a dashboard: a heading, a growing
// paragraph and a flex row footer.
func card(i int, extra string) string {
	return fmt.Sprintf(`<div class=card %s><h3>Card %d title</h3><p>Some words to wrap in the card number %d,
		with <b>bold</b> and <em>emphasis</em> that wrap.</p><footer><span>left %d</span><span>%d min</span></footer></div>`,
		extra, i, i, i, i)
}

// The measures of flex and grid items reused from the cache give the same
// PDF as measuring them again each time.
func TestMeasureCacheGivesTheSamePDF(t *testing.T) {
	root := testutil.ModuleRoot(t)
	const cardStyle = `body { font: 10px/1.3 testfont; margin: 0 }
		.card { display: flex; flex-direction: column; border: 1px solid; padding: 4px; break-inside: avoid }
		.card h3 { margin: 0 0 2px } .card p { flex: 1; margin: 0 }
		.card footer { display: flex; justify-content: space-between; font-size: 8px }`
	var cards, wideCards, rtlCards strings.Builder
	for i := range 24 {
		cards.WriteString(card(i, ""))
		extra := ""
		if i%5 == 0 {
			extra = `style="grid-column: span 2"`
		}
		wideCards.WriteString(card(i, extra))
		rtlCards.WriteString(card(i, `dir=rtl`))
	}
	documents := map[string]string{
		"grid of flex cards": `<style>@page { size: 400px 500px } ` + cardStyle + `
			.grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px }</style>
			<div class=grid>` + cards.String() + `</div>`,
		"spanning items and auto columns": `<style>@page { size: 420px 500px } ` + cardStyle + `
			.grid { display: grid; grid-template-columns: auto 1fr minmax(50px, max-content); gap: 4px }</style>
			<div class=grid>` + wideCards.String() + `</div>`,
		"right to left": `<style>@page { size: 400px 500px } ` + cardStyle + `
			.grid { display: grid; grid-template-columns: 1fr 2fr; gap: 6px }</style>
			<div class=grid dir=rtl>` + rtlCards.String() + `</div>`,
		"nested grids in flex": `<style>@page { size: 400px 300px } ` + cardStyle + `
			.row { display: flex; flex-wrap: wrap; gap: 4px; align-items: baseline }
			.row > * { flex: 1 1 120px }
			.grid { display: grid; grid-template-columns: 1fr 1fr; grid-auto-rows: minmax(20px, auto) }
			.pct { height: 50%; min-height: 10% } .fixed { width: 90px; margin: 0 5px }</style>` +
			repeat(`<div class=row><div class=grid>`+card(1, "")+card(2, `class=pct`)+`</div>
			<div class=fixed>`+card(3, "")+`</div><div class=grid>`+card(4, "")+`<div class=row>`+card(5, "")+card(6, "")+`</div></div></div>`, 8),
		"items with floats, positioned boxes and first letters": `<style>@page { size: 400px 400px } ` + cardStyle + `
			.grid { display: grid; grid-template-columns: repeat(2, 1fr) }
			.f { float: left; width: 30px; height: 10px } .rel { position: relative }
			.abs { position: absolute; top: 0; right: 0 } .card p::first-letter { font-size: 20px }</style>` +
			repeat(`<div class=grid><div class=card><h3>A</h3><p><span class=f></span>words around a float that wrap</p></div>
			<div class="card rel"><span class=abs>x</span><p>positioned</p></div>`+card(7, "")+`</div>`, 6),
		"column flex across pages": `<style>@page { size: 300px 200px } ` + cardStyle + `
			.col { display: flex; flex-direction: column; gap: 3px }</style>
			<div class=col>` + cards.String() + `</div>`,
	}
	for _, name := range []string{"bench/layout.html", "samples/report/report.html"} {
		source, err := os.ReadFile(filepath.Join(root, "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		documents[name] = string(source)
	}
	for name, source := range documents {
		t.Run(name, func(t *testing.T) {
			baseURL := urls.PathToURL(filepath.Join(root, "testdata", filepath.Dir(name)) + string(filepath.Separator))
			cached, sizes := renderMeasured(t, source, baseURL, true)
			measured, _ := renderMeasured(t, source, baseURL, false)
			if !bytes.Equal(withoutClock(cached), withoutClock(measured)) {
				t.Fatalf("the measure cache changes the PDF: %d bytes, %d without it", len(cached), len(measured))
			}
			if strings.Contains(source, "flex") && sizes.Results == 0 {
				t.Fatal("no measure was kept")
			}
		})
	}
}

// The measure cache keeps a bounded number of entries however many boxes a
// document measures.
func TestMeasureCacheIsBounded(t *testing.T) {
	const limit = 50
	layout.LimitMeasureEntries(t, limit)
	var cards strings.Builder
	for i := range 60 {
		cards.WriteString(card(i, ""))
	}
	source := `<style>body { font: 10px testfont } .card { display: flex; flex-direction: column }
		.card footer { display: flex } .grid { display: grid; grid-template-columns: 1fr 1fr }</style>
		<div class=grid>` + cards.String() + `</div>`
	cached, sizes := renderMeasured(t, source, "", true)
	for _, n := range []int{sizes.Results, sizes.Origins, sizes.Safe, sizes.Widths} {
		if n > limit {
			t.Fatalf("the measure cache holds %d entries, more than %d", n, limit)
		}
	}
	if sizes.Results != limit || sizes.Origins != limit || sizes.Widths == 0 {
		t.Fatalf("the measure cache did not fill up: %+v", *sizes)
	}
	// Starting over gives the same layout.
	if measured, _ := renderMeasured(t, source, "", false); !bytes.Equal(withoutClock(cached), withoutClock(measured)) {
		t.Fatal("the bounded measure cache changes the PDF")
	}
}
