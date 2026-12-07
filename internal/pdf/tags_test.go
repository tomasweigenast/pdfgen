package pdf_test

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

const taggedDocument = `
<html lang="en">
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

func TestTagsOfInlineTable(t *testing.T) {
	writePDF(t, `
      <html lang="en"><table style="display: inline"><td>abc
    `, pdf.Options{Tags: true})
}

func TestTagsOfAnonymousTableCells(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
      <html lang="en"><table><tr><th>a<div>b</th><td>a<p>b</p>
    `, pdf.Options{Tags: true})
	if n := bytes.Count(out, []byte("/TH")); n != 1 {
		t.Errorf("%d /TH, want 1", n)
	}
	if n := bytes.Count(out, []byte("/TD")); n != 1 {
		t.Errorf("%d /TD, want 1", n)
	}
}

func TestTagsOfSplitTableWithCaption(t *testing.T) {
	testutil.AssertNoLogs(t)
	writePDF(t, `
      <html lang="en" style="font: 2px/1 testfont">
        <style>@page { size: 3px }</style>
        <table><caption>caption</caption><tr><td>td</td></tr></table>
      </html>
    `, pdf.Options{Tags: true})
}

func TestTagsOfNestedListsKeepOrder(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
      <html lang=fr><ul>
        <li>a</li>
        <li>
          ba
          <ul>
            <li>b1</li>
            <li>b2</li>
          </ul>
          bb
        </li>
        <li>c</li>
      </ul>
    `, pdf.Options{Tags: true})
	lists := regexp.MustCompile(`/S ?/L ?/K.*\[(.*)\]`).FindAllSubmatch(out, -1)
	number := regexp.MustCompile(`[1-9][0-9]*`)
	for _, list := range lists {
		var numbers []int
		for _, n := range number.FindAll(list[1], -1) {
			i, _ := strconv.Atoi(string(n))
			numbers = append(numbers, i)
		}
		if !slices.IsSorted(numbers) {
			t.Errorf("children of list are not in order: %v", numbers)
		}
	}
}

func TestTagsOfTableHeaders(t *testing.T) {
	out := writePDF(t, `
      <html lang="fr">
        <table>
          <thead>
            <th></th><th>1</th><th>2</th><th>3</th>
          </thead>
          <tr>
            <th scope="row">1</th><td>1-1</td><td>1-2</td>
          </tr>
          <tr>
            <th scope="row">2</th><td>2-1</td><td rowspan="2">2/3-2</td><td>2-3</td>
          </tr>
          <tr>
            <th scope="row">3</th><td>3-1</td><td>3-3</td>
          </tr>
          <tr>
            <th scope="row">4</th><td colspan="3">4-1/2/3</td>
          </tr>
        </table>
      </html>
    `, pdf.Options{Tags: true})
	if n := bytes.Count(out, []byte("/RowSpan 2")); n != 1 {
		t.Errorf("%d /RowSpan 2, want 1", n)
	}
	if n := bytes.Count(out, []byte("/ColSpan 3")); n != 1 {
		t.Errorf("%d /ColSpan 3, want 1", n)
	}
	table := regexp.MustCompile(`(.+) 0 obj\n.*/S /Table`).FindSubmatch(out)
	if table == nil {
		t.Fatal("no table structure element")
	}
	id := string(table[1])
	for _, headers := range []string{
		fmt.Sprintf("[(%[1]s-1-0) (%[1]s-0-1)]", id),
		fmt.Sprintf("[(%[1]s-2-0) (%[1]s-3-0) (%[1]s-0-2)]", id),
		fmt.Sprintf("[(%[1]s-4-0) (%[1]s-0-1) (%[1]s-0-2) (%[1]s-0-3)]", id),
	} {
		if !bytes.Contains(out, []byte(headers)) {
			t.Errorf("PDF has no headers %s", headers)
		}
	}
}

func TestTagsOfTableHeadersSpanningRows(t *testing.T) {
	out := writePDF(t, `
      <html lang="en">
        <table>
          <tr><th></th><th></th><th>A</th><th>B</th></tr>
          <tr><th scope="row" rowspan="2">G</th><th scope="row">x</th><td>1</td><td>2</td></tr>
          <tr><th scope="row">y</th><td>3</td><td>4</td></tr>
          <tr><td colspan="2">5</td><th colspan="2">C</th></tr>
          <tr><td>6</td><td>7</td><td>8</td><td>9</td></tr>
        </table>
      </html>
    `, pdf.Options{Tags: true})
	table := regexp.MustCompile(`(.+) 0 obj\n.*/S /Table`).FindSubmatch(out)
	if table == nil {
		t.Fatal("no table structure element")
	}
	id := string(table[1])
	for _, headers := range []string{
		fmt.Sprintf("[(%[1]s-1-0) (%[1]s-1-1) (%[1]s-0-2) (%[1]s-3-2)]", id),
		fmt.Sprintf("[(%[1]s-1-0) (%[1]s-1-1) (%[1]s-0-3) (%[1]s-3-2)]", id),
		fmt.Sprintf("[(%[1]s-1-0) (%[1]s-2-1) (%[1]s-0-2) (%[1]s-3-2)]", id),
		fmt.Sprintf("[(%[1]s-1-0) (%[1]s-2-1) (%[1]s-0-3) (%[1]s-3-2)]", id),
		fmt.Sprintf("[(%[1]s-0-0) (%[1]s-0-1)]", id),
		fmt.Sprintf("[(%[1]s-0-2) (%[1]s-3-2)]", id),
		fmt.Sprintf("[(%[1]s-0-3) (%[1]s-3-2)]", id),
	} {
		if !bytes.Contains(out, []byte(headers)) {
			t.Errorf("PDF has no headers %s", headers)
		}
	}
}

// pdfObjects returns the objects of an uncompressed PDF file by number.
func pdfObjects(file []byte) map[int]string {
	objects := map[int]string{}
	for _, m := range pdfObject.FindAllSubmatch(file, -1) {
		n, _ := strconv.Atoi(string(m[1]))
		objects[n] = string(m[2])
	}
	return objects
}

// structureTree returns the structure tree of an uncompressed PDF file: one
// line per structure element, indented by depth, with its type, its
// marked-content identifiers, its annotations and its alternate text.
func structureTree(t *testing.T, file []byte) string {
	t.Helper()
	objects := pdfObjects(file)
	ref := regexp.MustCompile(`(\d+) 0 R`)
	entry := func(object, key string) string {
		m := regexp.MustCompile(`/` + key + ` (\[[^\]]*\]|\([^)]*\)|/\w+|\d+ 0 R|\d+)`).FindStringSubmatch(object)
		if m == nil {
			return ""
		}
		return m[1]
	}
	refs := func(s string) []int {
		var out []int
		for _, m := range ref.FindAllStringSubmatch(s, -1) {
			n, _ := strconv.Atoi(m[1])
			out = append(out, n)
		}
		return out
	}
	catalog := regexp.MustCompile(`/StructTreeRoot (\d+) 0 R`).FindSubmatch(file)
	if catalog == nil {
		t.Fatal("PDF has no structure tree")
	}
	root, _ := strconv.Atoi(string(catalog[1]))
	var b strings.Builder
	var walk func(n, depth int)
	walk = func(n, depth int) {
		object := objects[n]
		b.WriteString(strings.Repeat("  ", depth))
		if entry(object, "Type") == "/OBJR" {
			annot := objects[refs(entry(object, "Obj"))[0]]
			fmt.Fprintf(&b, "%s %s\n", entry(annot, "Subtype"), entry(annot, "StructParent"))
			return
		}
		kids := entry(object, "K")
		b.WriteString(entry(object, "S")[1:])
		if mcids := strings.Fields(strings.Trim(ref.ReplaceAllString(kids, ""), "[]")); len(mcids) > 0 {
			b.WriteString(" " + strings.Join(mcids, ","))
		}
		if alt := entry(object, "Alt"); alt != "" {
			b.WriteString(" " + alt)
		}
		b.WriteString("\n")
		for _, kid := range refs(kids) {
			walk(kid, depth+1)
		}
	}
	for _, kid := range refs(entry(objects[root], "K")) {
		walk(kid, 0)
	}
	return b.String()
}

func TestTagsOfDocument(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
      <html lang="en">
        <style>@page { @top-center { content: "head" } }</style>
        <h1>title</h1>
        <p>text <a href="https://example.com">link</a> <span>span</span></p>
        <img src="pattern.png" alt="pattern">
        <ol><li>item</li></ol>
        <dl><dt>term</dt><dd>definition</dd></dl>
        <table><caption>caption</caption><tr><th>h</th><td>d</td></tr></table>
        <article>article</article>
      </html>
    `, pdf.Options{Tags: true})
	want := `Document
  H1
    Span 0
  P
    Span 1
    Link 2
      /Link 1
    Span 3
    Span
      Span 4
  NonStruct
    Figure 5 (pattern)
    Span 6
  L
    LI
      Lbl
        Span 15
      LBody
        Span 7
  NonStruct
    L
      LI
        LBody
          Span 8
      LI
        LBody
          Span 9
    Span 10
  Table
    Caption
      Span 11
    TBody
      TR
        TH
          Span 12
        TD
          Span 13
  Art
    Span 14
`
	if got := structureTree(t, out); got != want {
		t.Errorf("structure tree:\n%s\nwant:\n%s", got, want)
	}
	for _, entry := range []string{
		"/Lang (en)",
		"/MarkInfo <</Marked true>>",
		"/ViewerPreferences <</DisplayDocTitle true>>",
		"/Contents (https://example.com)",
		"/StructParent 1",
		"/Nums [0 [",
	} {
		if !bytes.Contains(out, []byte(entry)) {
			t.Errorf("PDF has no %q", entry)
		}
	}
}

func TestTagsOfFormFields(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
      <html lang="en"><p><input name="a"> <a href="#p" id="p">link</a></p>
      <p style="break-before: page"><input type="checkbox" name="b"></p>
    `, pdf.Options{Tags: true, Forms: true}, boxtest.WithForms())
	want := `P
  NonStruct
    Form
      /Widget 2
  Span 0
  Link 1
    /Link 3
P
  NonStruct
    Form
      /Widget 4
`
	got := structureTree(t, out)
	if got = strings.Join(strings.SplitAfter(got, "\n")[1:], ""); !strings.HasPrefix(got, "  ") {
		t.Fatalf("structure tree:\n%s", got)
	}
	got = strings.ReplaceAll(strings.TrimPrefix(got, "  "), "\n  ", "\n")
	if got != want {
		t.Errorf("structure tree:\n%s\nwant:\n%s", got, want)
	}
	// The annotations follow the pages in the parent tree.
	nums := regexp.MustCompile(`/Nums \[0 \[[^\]]*\] 1 \[[^\]]*\] 2 \d+ 0 R 3 \d+ 0 R 4 \d+ 0 R\]`)
	if !nums.Match(out) {
		t.Error("parent tree does not list the annotations after the pages")
	}
}

func TestTagsOfImagesNeedAlternateText(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	out := writePDF(t, `<html lang="en"><img src="pattern.png">`, pdf.Options{Tags: true})
	if !bytes.Contains(out, []byte("/S /Figure")) {
		t.Error("PDF has no figure")
	}
	if lines := logs.Lines(); len(lines) != 1 || !strings.Contains(lines[0], `Image "pattern.png" has no required alt description`) {
		t.Errorf("logs = %q", lines)
	}
}

func TestTagsOfSVGUseTheirTitle(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
      <html lang="en"><svg width="10" height="10"><title>square</title><rect width="5" height="5"/></svg>
    `, pdf.Options{Tags: true})
	if !regexp.MustCompile(`/S /Figure.*/Alt \(square\)`).Match(out) {
		t.Error("figure has no alternate text")
	}
}

func TestTagsWithoutLanguage(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	out := writePDF(t, `<p>abc</p>`, pdf.Options{Tags: true})
	if !bytes.Contains(out, []byte("/Lang ()")) {
		t.Error("PDF has no empty language")
	}
	if lines := logs.Lines(); len(lines) != 1 || !strings.Contains(lines[0], `Missing required "lang" attribute`) {
		t.Errorf("logs = %q", lines)
	}
}

func TestTagsNamespaceFollowsPDFVersion(t *testing.T) {
	for _, tt := range []struct {
		version   string
		namespace bool
	}{
		{"", false},
		{"1.7", false},
		{"2.0", true},
	} {
		out := writePDF(t, `<html lang="en"><body>abc`, pdf.Options{Tags: true, PDFVersion: tt.version})
		if got := bytes.Contains(out, []byte("/Type /Namespace")); got != tt.namespace {
			t.Errorf("version %q: namespace %v, want %v", tt.version, got, tt.namespace)
		}
	}
}

func TestUntaggedPDFHasNoStructureTree(t *testing.T) {
	out := writePDF(t, `<html lang="en"><a href="https://example.com">link</a>`, pdf.Options{})
	for _, entry := range []string{"/StructTreeRoot", "/MarkInfo", "/StructParent", "/Contents (https"} {
		if bytes.Contains(out, []byte(entry)) {
			t.Errorf("untagged PDF has %q", entry)
		}
	}
}

func TestTagsOfListItemOutsideOfList(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<html lang="en"><p>x</p><li>a<ul><li>b</li></ul></li><p>y</p>`, pdf.Options{Tags: true})
	want := `Document
  P
    Span
  L
    LI
      Lbl
        Span
      LBody
        Span
  LI
    Lbl
      Span
    LBody
      Span
  P
    Span
`
	got := regexp.MustCompile(` [\d,]+`).ReplaceAllString(structureTree(t, out), "")
	if got != want {
		t.Errorf("structure tree:\n%s\nwant:\n%s", got, want)
	}
}
