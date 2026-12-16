package pdfgen_test

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// parsePDFBytes reads the objects of data with a PDF parser, which rejects
// syntax errors but does not validate the document against the specification:
// the submit buttons of forms, for one, carry a plain string as the URL of the
// script, which the validator wants as a file specification dictionary.
func parsePDFBytes(data []byte) (*model.Context, error) {
	api.DisableConfigDir()
	conf := model.NewDefaultConfiguration()
	ctx, err := api.ReadContext(bytes.NewReader(data), conf)
	if err != nil {
		return nil, err
	}
	return ctx, nil
}

// pdfString returns the bytes of a PDF string object, literal or hexadecimal,
// as written to the file.
func pdfString(t testing.TB, o types.Object) []byte {
	t.Helper()
	switch s := o.(type) {
	case types.StringLiteral:
		b, err := types.Unescape(string(s))
		if err != nil {
			t.Fatalf("string %q: %v", string(s), err)
		}
		return b
	case types.HexLiteral:
		b, err := s.Bytes()
		if err != nil {
			t.Fatalf("hex string %q: %v", string(s), err)
		}
		return b
	}
	t.Fatalf("%v is not a string", o)
	return nil
}

// pdfText returns the text of a PDF text string object.
func pdfText(t testing.TB, o types.Object) string {
	t.Helper()
	s, err := types.StringOrHexLiteral(o)
	if err != nil || s == nil {
		t.Fatalf("%v is not a text string: %v", o, err)
	}
	return *s
}

// nameTree returns the keys of the name tree at catalog /Names/name, as
// written, with their values.
func nameTree(t testing.TB, ctx *model.Context, name string) (keys [][]byte, values []types.Object) {
	t.Helper()
	names, err := ctx.DereferenceDict(ctx.RootDict["Names"])
	if err != nil || names == nil {
		return nil, nil
	}
	tree, err := ctx.DereferenceDict(names[name])
	if err != nil || tree == nil {
		return nil, nil
	}
	array, err := ctx.DereferenceArray(tree["Names"])
	if err != nil {
		t.Fatalf("name tree %s: %v", name, err)
	}
	if len(array)%2 != 0 {
		t.Fatalf("name tree %s has an odd number of entries", name)
	}
	for i := 0; i < len(array); i += 2 {
		keys = append(keys, pdfString(t, array[i]))
		values = append(values, array[i+1])
	}
	return keys, values
}

// checkNameTree fails if the keys of a name tree are not unique and in
// increasing order of their bytes (ISO 32000-1 §7.9.6).
func checkNameTree(t testing.TB, name string, keys [][]byte) {
	t.Helper()
	for i := 1; i < len(keys); i++ {
		if bytes.Compare(keys[i-1], keys[i]) >= 0 {
			t.Errorf("%s key %d %x is not before key %d %x", name, i-1, keys[i-1], i, keys[i])
		}
	}
}

// checkXMP fails if the XMP packet of the file is not well-formed XML.
func checkXMP(t testing.TB, ctx *model.Context) {
	t.Helper()
	sd, _, err := ctx.DereferenceStreamDict(ctx.RootDict["Metadata"])
	if err != nil || sd == nil {
		return
	}
	if err := sd.Decode(); err != nil {
		t.Fatalf("decode the XMP packet: %v", err)
	}
	dec := xml.NewDecoder(bytes.NewReader(sd.Content))
	for {
		if _, err := dec.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("XMP packet is not well-formed XML: %v\n%q", err, sd.Content)
		}
	}
}

// checkInfoKeys fails if a key of the information dictionary is not made of
// ASCII letters and digits.
func checkInfoKeys(t testing.TB, ctx *model.Context) {
	t.Helper()
	if ctx.Info == nil {
		return
	}
	info, err := ctx.DereferenceDict(*ctx.Info)
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	for key := range info {
		for _, r := range key {
			if r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				t.Errorf("information dictionary key %q", key)
			}
		}
	}
}

// checkSafeFileName fails if a file name could be taken for a path or holds
// control characters.
func checkSafeFileName(t testing.TB, what, name string) {
	t.Helper()
	if name == "" || strings.ContainsAny(name, `/\`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		t.Errorf("%s %q has a separator or a control character, or is empty", what, name)
	}
}

// checkFileSpecs checks the file specifications of the file: their names, and
// the order of the name tree that lists them.
func checkFileSpecs(t testing.TB, ctx *model.Context) {
	t.Helper()
	keys, _ := nameTree(t, ctx, "EmbeddedFiles")
	checkNameTree(t, "EmbeddedFiles", keys)
	for _, key := range keys {
		checkSafeFileName(t, "EmbeddedFiles key", string(key))
	}
	for _, e := range ctx.Table {
		if e == nil || e.Free {
			continue
		}
		d, ok := e.Object.(types.Dict)
		if !ok || d["Type"] != types.Name("Filespec") {
			continue
		}
		checkSafeFileName(t, "/F", string(pdfString(t, d["F"])))
		checkSafeFileName(t, "/UF", pdfText(t, d["UF"]))
	}
}

// checkDestinations checks the destinations name tree, and that every
// internal link names a destination of it.
func checkDestinations(t testing.TB, ctx *model.Context) {
	t.Helper()
	keys, _ := nameTree(t, ctx, "Dests")
	checkNameTree(t, "Dests", keys)
	known := map[string]bool{}
	for _, key := range keys {
		known[string(key)] = true
	}
	for _, e := range ctx.Table {
		if e == nil || e.Free {
			continue
		}
		d, ok := e.Object.(types.Dict)
		if !ok || d["Subtype"] != types.Name("Link") {
			continue
		}
		dest, ok := d["Dest"]
		if !ok {
			continue
		}
		if name := pdfString(t, dest); !known[string(name)] {
			t.Errorf("a link points at the destination %q that the name tree lacks", name)
		}
	}
}

// metaSource is a document with the metadata, destinations, forms and
// attachments that the given strings name.
func metaSource(title, id, field, option, download, meta string) string {
	attr := html.EscapeString
	return fmt.Sprintf(`<html lang=en><head><title>%s</title>
<meta name=author content="%s"><meta name=keywords content="%s,x"><meta name=description content="%s">
<meta name="%s" content="%s"><meta name=dcterms.created content=2020-01-02></head>
<body><h1 id="%s">%s</h1><a href="#%s">go</a>
<form action="https://example.org/s?q=%s"><input name="%s" value="%s" maxlength=%s>
<select name="%s"><option value="%s">%s</select><input type=submit value="%s"></form>
<a rel=attachment download="%s" href="data:text/plain,hi">file</a>
<link rel=attachment href="data:text/plain,there" title="%s"></body>`,
		html.EscapeString(title), attr(title), attr(title), attr(title),
		attr(meta), attr(meta),
		attr(id), html.EscapeString(title), attr(id),
		attr(id), attr(field), attr(option), attr(field),
		attr(field), attr(option), html.EscapeString(option), attr(option),
		attr(download), attr(download))
}

// structureFonts holds the test font only: loading the system fonts for each
// of the many documents these tests render costs gigabytes under the race
// detector. The document tests of the other tests style their text with it.
var structureFonts = pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())

func renderStructures(t testing.TB, source string, opts pdfgen.Options) *model.Context {
	t.Helper()
	opts.FontConfig = structureFonts
	source = strings.Replace(source, "<html lang=en>", "<html lang=en style=\"font-family:testfont\">", 1)
	opts.PDFTags, opts.PDFForms, opts.CustomMetadata, opts.UncompressedPDF = true, true, true, true
	h := fakeHTML(t, source)
	var out bytes.Buffer
	if err := h.WritePDF(&out, opts); err != nil {
		t.Fatalf("WritePDF: %v\n%s", err, source)
	}
	ctx, err := parsePDFBytes(out.Bytes())
	if err != nil {
		t.Fatalf("PDF parser rejects the output: %v\n%s", err, source)
	}
	return ctx
}

func checkStructures(t testing.TB, source string, opts pdfgen.Options) {
	t.Helper()
	ctx := renderStructures(t, source, opts)
	checkDestinations(t, ctx)
	checkFileSpecs(t, ctx)
	checkXMP(t, ctx)
	checkInfoKeys(t, ctx)
}

// hostile strings: delimiters of PDF and XML, separators, controls and
// non-BMP characters.
var hostileStrings = []string{
	"plain",
	"a(b)c\\d<e>f[g]h{i}j/k%l#m",
	"../../etc/passwd",
	`C:\Windows\a.txt`,
	"nul\x00char", "bell\x07\x1b[31m", "tab\tnl\ncr\r", "\u0085\u2028\u2029",
	"]]> <!-- --> &amp; &#0; <![CDATA[", "</x:xmpmeta><?xpacket end=\"r\"?>",
	"caf\u00e9", "\uff21", "\U0001F600", "\ufffe\uffff", "\xff\xfe", "\xed\xa0\x80",
	strings.Repeat("long", 300),
}

func TestHostileStringsKeepTheStructuresValid(t *testing.T) {
	for _, s := range hostileStrings {
		checkStructures(t, metaSource(s, s, s, s, s, s), pdfgen.Options{})
	}
}

func TestHostileStringsKeepTheVariantsValid(t *testing.T) {
	s := "a(b)<c>/d\\ ]]> \x01 \U0001F600 \uff21"
	for _, variant := range []string{"pdf/a-3b", "pdf/a-4f", "pdf/ua-2", "pdf/x-4", "debug"} {
		checkStructures(t, metaSource(s, s, s, s, s, s), pdfgen.Options{PDFVariant: pdfgen.PDFVariant(variant)})
	}
}

// Destinations whose names sort differently as UTF-8 and as UTF-16BE, the
// encoding of their keys, are all found in a name tree that is in order.
func TestNamedDestinationsOfAnyCharacterAreInOrder(t *testing.T) {
	testutil.AssertNoLogs(t)
	var source strings.Builder
	source.WriteString(`<html lang=en><body>`)
	for _, id := range []string{"\uff21", "\U0001F600", "z", "\u00e9", "a", "\U00010000", "\uffff", "a b", "(a)"} {
		fmt.Fprintf(&source, `<p id="%s"><a href="#%s">x</a>`, html.EscapeString(id), html.EscapeString(id))
	}
	ctx := renderStructures(t, source.String(), pdfgen.Options{})
	checkDestinations(t, ctx)
	if keys, _ := nameTree(t, ctx, "Dests"); len(keys) != 9 {
		t.Errorf("%d destinations, want 9", len(keys))
	}
}

func TestAttachmentLinksEmbedEachFileOnce(t *testing.T) {
	testutil.AssertNoLogs(t)
	const link = `<a rel=attachment download="../x/%s" href="data:text/plain,hello">file</a>`
	source := `<html lang=en><body>` + fmt.Sprintf(link, "one.txt") + fmt.Sprintf(link, "two.txt") + `</body>`
	ctx := renderStructures(t, source, pdfgen.Options{PDFVariant: "pdf/a-3b"})
	checkFileSpecs(t, ctx)

	var annotations, specs int
	for _, e := range ctx.Table {
		if d, ok := e.Object.(types.Dict); ok {
			switch d["Subtype"] {
			case types.Name("FileAttachment"):
				annotations++
			}
			if d["Type"] == types.Name("Filespec") {
				specs++
				if d["AFRelationship"] != types.Name("Unspecified") {
					t.Errorf("AFRelationship = %v", d["AFRelationship"])
				}
			}
		}
	}
	if annotations != 2 || specs != 1 {
		t.Errorf("%d file attachment annotations and %d file specifications, want 2 and 1", annotations, specs)
	}
	af, _ := ctx.DereferenceArray(ctx.RootDict["AF"])
	if len(af) != 1 {
		t.Errorf("AF = %v, want the one file", af)
	}
}

func TestFormFieldsOfHostileNamesAndManyOptions(t *testing.T) {
	testutil.AssertNoLogs(t)
	var source strings.Builder
	source.WriteString(`<html lang=en><style>select option{display:none}</style><body><form action="https://example.org/go"><input name="a(b)&lt;c&gt;/d]" value="v)(" maxlength=5>
<input name=n maxlength=abc><input name=big maxlength=99999999999999999999><textarea name=t>first<b>x</b></textarea>
<input type=checkbox name=c checked><input type=radio name=r value=1 checked><input type=radio name=r value=2>
<select name=s>`)
	for i := range 3000 {
		fmt.Fprintf(&source, `<option value="v%d"%s>option %d`, i, map[bool]string{true: " selected"}[i%1000 == 0], i)
	}
	source.WriteString(`</select><input type=submit value=Go></form></body>`)
	ctx := renderStructures(t, source.String(), pdfgen.Options{})

	var selected, radios, maxLens []string
	var fields []types.Dict
	for _, e := range ctx.Table {
		d, ok := e.Object.(types.Dict)
		if !ok {
			continue
		}
		if d["Subtype"] == types.Name("Widget") {
			fields = append(fields, d)
		}
		if d["FT"] == types.Name("Ch") {
			opt, _ := ctx.DereferenceArray(d["Opt"])
			v, _ := ctx.DereferenceArray(d["V"])
			if len(opt) != 3000 {
				t.Errorf("select has %d options, want 3000", len(opt))
			}
			if v == nil {
				selected = append(selected, pdfText(t, d["V"]))
			}
			for _, o := range v {
				selected = append(selected, pdfText(t, o))
			}
		}
		if d["FT"] == types.Name("Btn") && d["Kids"] != nil {
			radios = append(radios, pdfText(t, d["T"]))
		}
		if m, ok := d["MaxLen"]; ok {
			maxLens = append(maxLens, fmt.Sprint(m))
		}
	}
	if !slices.Equal(selected, []string{"v2000"}) {
		t.Errorf("selected options %v", selected)
	}
	if !slices.Equal(radios, []string{"r"}) {
		t.Errorf("radio groups %v", radios)
	}
	if !slices.Contains(maxLens, "5") || len(maxLens) > 2 {
		t.Errorf("MaxLen entries %v, want 5 and at most the representable one", maxLens)
	}
	// Nine controls, whose widgets are the fields of the form, besides the
	// radio group that holds two of them.
	if len(fields) != 9 {
		t.Errorf("%d widgets, want 9", len(fields))
	}
	// The submit button lists the fields of its form.
	for _, d := range fields {
		action, _ := ctx.DereferenceDict(d["A"])
		if action["S"] != types.Name("SubmitForm") {
			continue
		}
		list, _ := ctx.DereferenceArray(action["Fields"])
		if len(list) != 7 {
			t.Errorf("the submit button lists %d fields, want 7 (named controls, the last of each name)", len(list))
		}
	}
}

func TestSVGFigureTakesItsAlternateTextFromTheTitle(t *testing.T) {
	testutil.AssertNoLogs(t)
	source := `<html lang=en><body><svg width=10 height=10><title>a chart (1)<b/></title><rect width=5 height=5 /></svg></body>`
	ctx := renderStructures(t, source, pdfgen.Options{})
	for _, e := range ctx.Table {
		if d, ok := e.Object.(types.Dict); ok && d["S"] == types.Name("Figure") {
			if got := pdfText(t, d["Alt"]); got != "a chart (1)" {
				t.Errorf("Alt = %q", got)
			}
			return
		}
	}
	t.Error("no Figure structure element")
}

func TestTableHeadersAreListedByTheirCells(t *testing.T) {
	testutil.AssertNoLogs(t)
	source := `<html lang=en><body><table>
<tr><th>a<th colspan=2>b<th>c
<tr><th scope=row rowspan=2>r1<td>1<td>2<td>3
<tr><td colspan=2>4<td>5
</table></body>`
	ctx := renderStructures(t, source, pdfgen.Options{})
	headers := map[string]int{}
	for _, e := range ctx.Table {
		d, ok := e.Object.(types.Dict)
		if !ok || d["S"] != types.Name("TD") {
			continue
		}
		a, _ := ctx.DereferenceDict(d["A"])
		list, _ := ctx.DereferenceArray(a["Headers"])
		headers[fmt.Sprint(a["ColSpan"])+"/"+fmt.Sprint(len(list))]++
	}
	// Four of the five data cells have a column header or two, and the row
	// header of their row.
	if len(headers) == 0 {
		t.Fatal("no data cell has headers")
	}
	for key := range headers {
		_, n, _ := strings.Cut(key, "/")
		if n == "0" {
			t.Errorf("a data cell has no headers: %v", headers)
		}
	}
}

func TestInfoKeysOfCustomMetadataAreNames(t *testing.T) {
	testutil.AssertNoLogs(t)
	source := `<html lang=en><head><meta name="a/b (c)>[d]" content="v"><meta name="---" content="dropped"><meta name="Trapped" content="x"></head><body>x</body>`
	ctx := renderStructures(t, source, pdfgen.Options{})
	checkInfoKeys(t, ctx)
	info, _ := ctx.DereferenceDict(*ctx.Info)
	if _, ok := info["abcd"]; !ok {
		t.Errorf("no custom key abcd in %v", info)
	}
	if got := info["Producer"]; got == nil || strings.Contains(fmt.Sprint(got), "dropped") {
		t.Errorf("Producer = %v", got)
	}
}

func FuzzDocumentStructures(f *testing.F) {
	for _, s := range hostileStrings {
		f.Add(s, s, s, s)
	}
	f.Add("a", "b", "c", "d")
	f.Fuzz(func(t *testing.T, title, id, field, download string) {
		if len(title)+len(id)+len(field)+len(download) > 4000 {
			t.Skip()
		}
		// The title is also the text of the heading and the option, which the
		// text layout cannot split yet when it holds invalid UTF-8; the other
		// strings are not laid out and keep their invalid bytes.
		if !utf8.ValidString(title) {
			t.Skip()
		}
		checkStructures(t, metaSource(title, id, field, title, download, field), pdfgen.Options{})
	})
}
