package pdfgen_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/fuzzdoc"
	"github.com/tomasweigenast/pdfgen/internal/testutil/heapbudget"
)

// offlineFetcher serves data: URLs and the test resources on disk, and fails
// every network URL, so fuzz iterations never block on a remote host.
type offlineFetcher struct{ inner pdfgen.Fetcher }

func (f offlineFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error) {
	if strings.HasPrefix(url, "data:") || strings.HasPrefix(url, "file:") {
		return f.inner.Fetch(ctx, url, headers)
	}
	return nil, errors.New("network disabled in fuzzing")
}

// nonFinite matches the spellings of NaN and infinities that a careless float
// formatter writes. PDF numbers have no such values (ISO 32000-2 §7.3.3), so
// any of them in a content stream is a corrupt operand.
var nonFinite = regexp.MustCompile(`(?i)\b(nan|[+-]?inf(inity)?)\b`)

// renderFuzzFonts loads the test font only, so iterations are cheap and do
// not depend on the fonts of the machine.
const renderFuzzFonts = `<style>@font-face{font-family:t;src:url(testfont.otf)}` +
	`html{font-family:t;font-size:8px}</style>`

// FuzzRender renders generated documents that use every feature group and
// checks the invariants that hold for any input: no panic, termination, a
// PDF that a relaxed parser accepts and content streams with finite numbers.
func FuzzRender(f *testing.F) {
	seeds := [][]byte{
		nil,
		[]byte("hello world, a plain seed"),
		bytes.Repeat([]byte{1}, 64),
		bytes.Repeat([]byte{3, 7, 255, 0, 12}, 40),
		[]byte("\x05\x02\x09\x03table\x01grid\x04flex\x08svg\x0bimg\x0c"),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	base := testutil.ResourceURL(f, "testfont.otf")
	fonts := pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())
	fetcher := offlineFetcher{pdfgen.NewDefaultFetcher()}
	api.DisableConfigDir()
	f.Fuzz(func(t *testing.T, data []byte) {
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		// Nested footnotes in columns lay out the footnote area hundreds of
		// times: 8 s and 400 MB, which the race detector takes past 4 GB.
		if raceEnabled && strings.Contains(t.Name(), "footnote_columns_nesting") {
			t.Skip("too large for the race detector")
		}
		doc := fuzzdoc.Generate(data, fuzzdoc.Config{Features: fuzzdoc.All})
		doc = strings.Replace(doc, "<head>", "<head>"+renderFuzzFonts, 1)
		h, err := pdfgen.HTMLFromString(doc, pdfgen.WithBaseURL(base), pdfgen.WithFetcher(fetcher))
		if err != nil {
			return
		}
		var out bytes.Buffer
		if err := h.WritePDF(&out, pdfgen.Options{FontConfig: fonts}); err != nil {
			return
		}
		conf := model.NewDefaultConfiguration()
		conf.ValidationMode = model.ValidationRelaxed
		ctx, err := api.ReadValidateAndOptimize(bytes.NewReader(out.Bytes()), conf)
		if err != nil {
			t.Fatalf("PDF parser rejects the output: %v\n%s", err, doc)
		}
		checkFiniteContent(t, ctx, doc)
	})
}

// checkFiniteContent scans the page content streams and the form XObjects
// and tiling patterns, which hold drawing operators too.
func checkFiniteContent(t *testing.T, ctx *model.Context, doc string) {
	t.Helper()
	for i := 1; i <= ctx.PageCount; i++ {
		d, _, _, err := ctx.PageDict(i, false)
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		content, err := ctx.PageContent(d, i)
		if err != nil && !errors.Is(err, model.ErrNoContent) {
			t.Fatalf("page %d content: %v", i, err)
		}
		if m := nonFinite.Find(content); m != nil {
			t.Fatalf("page %d content has %q\n%s", i, m, doc)
		}
	}
	for n, e := range ctx.Table {
		if e == nil || e.Free {
			continue
		}
		sd, ok := e.Object.(types.StreamDict)
		if !ok {
			continue
		}
		subtype, typ := sd.Subtype(), sd.Type()
		if (subtype == nil || *subtype != "Form") && (typ == nil || *typ != "Pattern") {
			continue
		}
		if err := sd.Decode(); err != nil {
			t.Fatalf("object %d: %v", n, err)
		}
		if m := nonFinite.Find(sd.Content); m != nil {
			t.Fatalf("object %d has %q\n%s", n, m, doc)
		}
	}
}
