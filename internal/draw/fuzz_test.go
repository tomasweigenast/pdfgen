package draw_test

import (
	"bytes"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/testutil/fuzzdoc"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// fatal is what a rendering helper throws when it calls Fatalf: the page could
// not be built, which is a result for hostile documents and not a failure of
// the drawing.
type fatal struct{ msg string }

// recorder is a testing.TB that turns Fatalf into a panic with a fatal, so
// that a document that cannot be rendered can be skipped while a panic of the
// drawing code still fails the fuzzer.
type recorder struct{ testing.TB }

func (r recorder) Fatalf(format string, args ...any) { panic(fatal{fmt.Sprintf(format, args...)}) }
func (r recorder) Fatal(args ...any)                 { panic(fatal{fmt.Sprint(args...)}) }
func (r recorder) FailNow()                          { panic(fatal{"FailNow"}) }

// render returns the uncompressed PDF of html, or false when the document
// cannot be rendered.
func render(t testing.TB, html string) (pdf []byte, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, isFatal := r.(fatal); !isFatal {
				panic(r)
			}
			ok = false
		}
	}()
	return rendertest.PDF(recorder{t}, html), true
}

// textStreams returns what is outside of the streams of a PDF, and its
// streams that hold text, which are the content streams of pages, forms and
// patterns. Binary streams (images, fonts) are left out.
func textStreams(pdf []byte) (outside []byte, streams [][]byte) {
	for {
		i := bytes.Index(pdf, []byte("stream\n"))
		if i < 0 {
			return append(outside, pdf...), streams
		}
		outside = append(outside, pdf[:i]...)
		rest := pdf[i+len("stream\n"):]
		j := bytes.Index(rest, []byte("\nendstream"))
		if j < 0 {
			return append(outside, rest...), streams
		}
		body := rest[:j]
		if !bytes.ContainsFunc(body, func(r rune) bool { return r == 0 || r >= 0x80 }) {
			streams = append(streams, body)
		}
		pdf = rest[j+len("\nendstream"):]
	}
}

var fuzzNonFinite = regexp.MustCompile(`(?i)\b(nan|[+-]?inf)\b`)

// checkDrawing checks what holds for the drawing of any document: numbers
// are finite, saves and restores of the graphics state balance, and the size
// of the content is bounded by the size of the input.
func checkDrawing(t *testing.T, pdf []byte, input int) {
	t.Helper()
	outside, streams := textStreams(pdf)
	if m := fuzzNonFinite.Find(outside); m != nil {
		t.Fatalf("the PDF has %q outside of its streams", m)
	}
	total := 0
	for _, s := range streams {
		total += len(s)
		if m := fuzzNonFinite.Find(s); m != nil {
			i := bytes.Index(s, m)
			t.Fatalf("a content stream has %q: ...%s...", m, s[max(0, i-80):min(len(s), i+40)])
		}
		depth := 0
		for _, line := range strings.Split(string(s), "\n") {
			switch line {
			case "q":
				depth++
			case "Q":
				depth--
				if depth < 0 {
					t.Fatalf("a content stream restores a state that it did not save")
				}
			}
		}
		if depth != 0 {
			t.Fatalf("a content stream leaves %d saved states open", depth)
		}
	}
	// A page of the content of a hostile document is large, but it has to
	// stay a multiple of the document and not of what the document asks for.
	if limit := maxContentPerInputByte*input + maxContentBase; total > limit {
		t.Fatalf("content streams are %d bytes for %d bytes of input, want at most %d", total, input, limit)
	}
}

// The bounds on the work of a render: no input of the fuzzer is worth more
// than this to a document of a few kilobytes.
const (
	maxRenderTime  = 10 * time.Second
	maxRenderAlloc = 1 << 30
)

// The bound on the content streams: a base for the skeleton of the pages and
// a number of bytes for each byte of input.
const (
	maxContentPerInputByte = 2000
	maxContentBase         = 4 << 20
)

// hostileDecoration are rules of the kinds of hostile values that the audit
// found: sub-pixel and huge widths of dashed borders, wave decorations,
// border images, tiles, shadows and transforms.
var hostileDecoration = []string{
	"div{border-style:dashed dotted;border-width:0.01px 1px;border-color:red blue;width:20000px}",
	"div{border:0.02px dotted red;border-radius:3px;width:20000px}",
	"div{border:2px dashed red;border-radius:1e9px 1px / 5px 1e9px}",
	"div{outline:0.02px dashed red;outline-offset:100000px}",
	"p{text-decoration:underline wavy;text-decoration-thickness:0.0005px;font-size:100px}",
	"p,div{margin-left:1e17px;text-decoration:underline wavy}",
	"p,div{position:relative;left:1e17px;text-decoration:underline dotted;text-decoration-thickness:0.1px}",
	"div{border:1px solid;border-image:url(pattern.png) 1 / 0.01px / 0 repeat;width:20000px}",
	"div{border:4px solid;border-image:url(pattern.png) 0 fill / 1e9px / 1e12 space}",
	"div{background:url(pattern.png) 0 0/0.001px 0.001px repeat;width:20000px;height:20000px}",
	"div{background:linear-gradient(red,blue) 0 0/0 0 space}",
	"div{box-shadow:0 0 1e9px 1e9px red,inset 0 0 1e9px 1e9px blue;border-radius:30px}",
	"div{box-shadow:0 0 calc(NaN*1px) calc(infinity*1px) red}",
	"div{transform:scale(1e200)}",
	"div{transform:scale(1e30)}div div{transform:scale(1e30)}div div div{transform:scale(1e30);background:url(pattern.png)}",
	"div{transform:rotate(calc(infinity*1deg))}",
	"div{transform:skewX(90deg)}div div{transform:skewY(90deg)}",
	"div{position:absolute;clip:rect(calc(NaN*1px),10px,10px,0);opacity:.5}",
	"div{position:relative;z-index:9223372036854775807}p{position:relative;z-index:-9223372036854775808}",
	"div{overflow:hidden;border-radius:5px;opacity:.9;transform:rotate(1deg)}",
	"div{column-count:3;column-rule:0.01px dashed red;column-gap:0}",
	"table{border-collapse:collapse}td{border:0.01px dotted blue}",
	"@page{bleed:1e9px;marks:crop cross}",
	"@page{bleed:0 5px 0 0;marks:crop cross}",
	"div{mask-border:url(pattern.png) 2 fill;border:3px solid}",
}

// FuzzDrawPage renders generated documents with decoration rules on top of
// the hostile values above and checks the stream that the drawing writes.
func FuzzDrawPage(f *testing.F) {
	f.Add([]byte(nil), "")
	f.Add([]byte("a plain seed with some text"), "")
	f.Add(bytes.Repeat([]byte{1, 4, 9}, 40), hostileDecoration[0])
	for i, css := range hostileDecoration {
		f.Add(bytes.Repeat([]byte{byte(i), 3, 7, 255, 0, 12}, 30), css)
	}
	f.Fuzz(func(t *testing.T, data []byte, css string) {
		if len(css) > 2<<10 {
			return
		}
		doc := fuzzdoc.Generate(data, fuzzdoc.Config{
			// Counters hold the leaders that make layout take memory without
			// bound; the drawing does not depend on them.
			Features: fuzzdoc.All &^ fuzzdoc.Counters,
		})
		// Text outside of ASCII, emoji above all, makes the font fallback load
		// system fonts of hundreds of megabytes on every render, and that is
		// what the fuzzer would measure.
		doc = strings.Map(func(r rune) rune {
			if r >= 0x80 {
				return 'x'
			}
			return r
		}, doc)
		doc = strings.Replace(doc, "<head>", "<head><style>@page{size:200px}</style>", 1)
		doc = strings.Replace(doc, "</head>", "<style>"+css+"</style></head>", 1)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		pdf, ok := render(t, doc)
		runtime.ReadMemStats(&after)
		if d := time.Since(start); d > maxRenderTime {
			t.Fatalf("rendering took %v, want at most %v\n%s", d, maxRenderTime, doc)
		}
		if a := after.TotalAlloc - before.TotalAlloc; a > maxRenderAlloc {
			t.Fatalf("rendering allocated %d MiB, want at most %d\n%s", a>>20, maxRenderAlloc>>20, doc)
		}
		if !ok {
			return
		}
		checkDrawing(t, pdf, len(doc))
	})
}
