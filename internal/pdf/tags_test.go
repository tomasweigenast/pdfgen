package pdf_test

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

const taggedDocument = `
<style>
  @page { size: 200px 150px; margin: 20px; background: yellow;
          @top-center { content: "head"; border: 1px solid red } }
  body { font-family: testfont; font-size: 4px; line-height: 1 }
  p { background: lime; border: 1px solid blue; outline: 1px dashed red;
      box-shadow: 1px 1px red }
  ul { background: url(pattern.png) }
  table { border-collapse: collapse }
  td { border: 1px solid black; background: url(pattern.png) no-repeat }
  div { border-top: 2px dotted green; border-left: 1px solid red; border-image: none }
  section { columns: 2; column-rule: 1px solid red }
</style>
<p>abc <a href="#x">link</a> <img src="pattern.png" alt="pattern"> def</p>
<ul><li>one</li><li>two</li></ul>
<table><tr><th>h</th><td>c</td></tr></table>
<div>block</div>
<img style="display: block" src="pattern.png" alt="block">
<section>a b c d</section>
<p style="break-before: page" id="x">second <span>page</span></p>`

var (
	pdfObject   = regexp.MustCompile(`(?s)(\d+) 0 obj\n(.*?)\nendobj`)
	pageObject  = regexp.MustCompile(`/Type /Page\b`)
	contentsRef = regexp.MustCompile(`/Contents (\d+) 0 R`)
	streamData  = regexp.MustCompile(`(?s)stream\n(.*?)\nendstream`)
	mcid        = regexp.MustCompile(`/MCID (\d+)`)
)

// markedContent lists, page by page, the marked-content operators of the
// content streams of an uncompressed PDF file: the tag of each BMC, the tag
// and marked-content identifier of each BDC and each EMC.
func markedContent(t *testing.T, file []byte) []string {
	t.Helper()
	objects := map[string][]byte{}
	var pages []string
	for _, m := range pdfObject.FindAllSubmatch(file, -1) {
		objects[string(m[1])] = m[2]
		if pageObject.Match(m[2]) {
			pages = append(pages, string(m[1]))
		}
	}
	var sequences []string
	for _, page := range pages {
		ref := contentsRef.FindSubmatch(objects[page])
		if ref == nil {
			t.Fatalf("page %s has no contents", page)
		}
		data := streamData.FindSubmatch(objects[string(ref[1])])
		if data == nil {
			t.Fatalf("contents %s of page %s is not a stream", ref[1], page)
		}
		var ops []string
		items := strings.Split(string(data[1]), "\n")
		for i, item := range items {
			switch item {
			case "BMC":
				ops = append(ops, items[i-1][1:])
			case "BDC":
				id := mcid.FindStringSubmatch(items[i-1])
				if id == nil {
					t.Fatalf("BDC without MCID: %q", items[i-1])
				}
				ops = append(ops, items[i-2][1:]+" "+id[1])
			case "EMC":
				ops = append(ops, "EMC")
			}
		}
		sequences = append(sequences, strings.Join(ops, " | "))
	}
	return sequences
}

func repeatOps(op string, n int) string {
	return strings.TrimSuffix(strings.Repeat(op+" | ", n), " | ")
}

func TestMarkedContentOfTaggedPages(t *testing.T) {
	testutil.AssertNoLogs(t)
	spans := func(from, to int) string {
		var ops []string
		for i := from; i <= to; i++ {
			ops = append(ops, "Span "+strconv.Itoa(i)+" | EMC")
		}
		return strings.Join(ops, " | ")
	}
	artifacts := func(n int) string { return repeatOps("Artifact | EMC", n) }
	want := []string{
		artifacts(13) + " | " + spans(0, 2) + " | Figure 3 | EMC | " + spans(4, 9) +
			" | Figure 10 | EMC | " + spans(11, 13) + " | " + artifacts(5) + " | " + spans(14, 14),
		artifacts(4) + " | " + spans(0, 1) + " | " + artifacts(5) + " | " + spans(2, 2),
	}
	got := markedContent(t, writePDF(t, taggedDocument, pdf.Options{Tags: true}))
	if len(got) != len(want) {
		t.Fatalf("%d pages, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("page %d:\n%s\nwant:\n%s", i, got[i], want[i])
		}
	}
}

func TestUntaggedPagesHaveNoMarkedContent(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, taggedDocument, pdf.Options{})
	for _, op := range []string{"BMC", "BDC", "EMC", "/StructParents", "/Tabs"} {
		if bytes.Contains(out, []byte(op)) {
			t.Errorf("untagged PDF has %q", op)
		}
	}
}

func TestTaggedPagesHaveStructParents(t *testing.T) {
	out := writePDF(t, taggedDocument, pdf.Options{Tags: true})
	for i := range 2 {
		entries := regexp.MustCompile(`/Tabs /S\s*/StructParents ` + strconv.Itoa(i) + `\b`)
		if !entries.Match(out) {
			t.Errorf("tagged PDF has no StructParents %d", i)
		}
	}
}

func TestTaggingDoesNotChangeTheDrawing(t *testing.T) {
	tagged := testutil.RasterizePDFPages(t, writePDF(t, taggedDocument, pdf.Options{Tags: true}), 1)
	untagged := testutil.RasterizePDFPages(t, writePDF(t, taggedDocument, pdf.Options{}), 1)
	if len(tagged) != len(untagged) {
		t.Fatalf("%d tagged pages, %d untagged pages", len(tagged), len(untagged))
	}
	for i := range tagged {
		width, height, got := testutil.ImagePixels(tagged[i])
		_, _, want := testutil.ImagePixels(untagged[i])
		testutil.AssertPixelsEqual(t, t.Name()+strconv.Itoa(i), width, height, got, want, 0)
	}
}
