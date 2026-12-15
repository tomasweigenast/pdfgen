package pdfgen_test

import (
	"io"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// fontHeavyDocs are documents whose memory is dominated by system fonts:
// large fallback fonts for several scripts, CJK fonts, a color emoji font,
// the weights of one CJK family and many Latin families. The fonts depend
// on the system; the documents render everywhere, with fallbacks.
var fontHeavyDocs = map[string]string{
	"multi": `<meta charset=utf-8>` + strings.Repeat(`<p>Hello world · مرحبا بالعالم · नमस्ते दुनिया · שָׁלוֹם עוֹלָם · 日本語 · 한국어 · Привет мир · Γειά σου · สวัสดีชาวโลก · გამარჯობა · Բարեւ · வணக்கம்</p>`, 20),
	"cjk":   `<meta charset=utf-8><p>` + strings.Repeat(`日本語のテキスト、「括弧」。漢字と仮名。`, 200) + `</p>`,
	"emoji": `<meta charset=utf-8><p>Hello 😀 🎉 👍🏽 🇦🇷</p>`,
	"weights": func() string {
		var b strings.Builder
		b.WriteString(`<meta charset=utf-8><div style="font-family: Apple SD Gothic Neo, Noto Sans CJK KR, sans-serif">`)
		for w := 100; w <= 900; w += 100 {
			b.WriteString(`<p style="font-weight:` + strconv.Itoa(w) + `">가 나 한 글 각 깔 땅 쀍 Latin</p>`)
		}
		return b.String() + `</div>`
	}(),
	"families": func() string {
		var b strings.Builder
		b.WriteString(`<meta charset=utf-8>`)
		text := `The office staff waved at the AVATAR team; a fluffy toffee affair, quickly finished by twelve o'clock. `
		for _, f := range []string{"Georgia", "Times New Roman", "Helvetica", "Courier New", "Verdana", "Trebuchet MS", "Palatino", "Avenir", "Futura", "Gill Sans", "Optima", "Baskerville", "Didot", "Menlo", "Hoefler Text", "American Typewriter", "DejaVu Sans", "Liberation Serif"} {
			b.WriteString(`<p style="font-family:'` + f + `'">` + text + `<b>` + text + `</b><i>` + text + `</i></p>`)
		}
		return b.String()
	}(),
}

// heapLiveMiB returns the bytes of live heap objects after full
// collections, in MiB. The second collection frees what the cleanups of the
// first one released.
func heapLiveMiB() float64 {
	runtime.GC()
	runtime.GC()
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(s)
	return float64(s[0].Value.Uint64()) / (1 << 20)
}

// renderFontHeavy renders and writes a document with a new font
// configuration, as the command line does, and returns the growth of the
// live heap in MiB after the layout and after writing, while the document is
// still in use.
func renderFontHeavy(tb testing.TB, src string) (afterRender, afterWrite float64) {
	tb.Helper()
	base := heapLiveMiB()
	h, err := pdfgen.HTMLFromString(src)
	if err != nil {
		tb.Fatal(err)
	}
	opts := pdfgen.Options{FontConfig: pdfgen.NewFontConfiguration()}
	doc, err := h.Render(opts)
	if err != nil {
		tb.Fatal(err)
	}
	afterRender = heapLiveMiB() - base
	if err := doc.WritePDF(io.Discard, opts); err != nil {
		tb.Fatal(err)
	}
	afterWrite = heapLiveMiB() - base
	runtime.KeepAlive(doc)
	return afterRender, afterWrite
}

// fontHeavyLive keeps the first live heap measurement of each document:
// later ones would count fonts that earlier renders left to be collected.
var fontHeavyLive = map[string][2]float64{}

// BenchmarkFontHeavyMemory reports, for each font-heavy document, the
// allocations of a render and write with a new font configuration, and the
// live heap that the document and its fonts add: live-render-MiB after the
// layout and live-write-MiB after writing the PDF. Font tables copied to the
// heap show up in the live heap; outline tables borrowed from mapped files
// do not. The live heap is measured before any other render in the process,
// so run one document at a time for it, for example
// -bench 'FontHeavyMemory/multi$'.
func BenchmarkFontHeavyMemory(b *testing.B) {
	for _, name := range []string{"multi", "cjk", "emoji", "weights", "families"} {
		b.Run(name, func(b *testing.B) {
			src := fontHeavyDocs[name]
			live, ok := fontHeavyLive[name]
			if !ok {
				live[0], live[1] = renderFontHeavy(b, src)
				fontHeavyLive[name] = live
			}
			render, write := live[0], live[1]
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				h, err := pdfgen.HTMLFromString(src)
				if err != nil {
					b.Fatal(err)
				}
				opts := pdfgen.Options{FontConfig: pdfgen.NewFontConfiguration()}
				doc, err := h.Render(opts)
				if err != nil {
					b.Fatal(err)
				}
				if err := doc.WritePDF(io.Discard, opts); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(render, "live-render-MiB")
			b.ReportMetric(write, "live-write-MiB")
		})
	}
}
