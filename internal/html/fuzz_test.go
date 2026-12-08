package html

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzParseDocument(f *testing.F) {
	for _, seed := range []string{
		`<!doctype html><title>sample</title><p>text`,
		`<html><body><img src="x"></body></html>`,
		`<div><span></div>`, `<!-- unfinished`,
		`<base href="http://a/b/"><link rel="ATTACHMENT stylesheet" href=f title=t><meta name=keywords content="a, b,a">`,
		`<meta name=dcterms.created content=2024-01-02T03:04Z><meta name=AUTHOR content=x><html lang=fr>`,
		`<svg><x"y/><foreignObject><p xmlns:xlink=x>t</foreignObject><a xlink:href=#a>&#0;</a></svg>`,
		`<math><mi>x</mi><annotation-xml encoding=text/html><div>`,
		`<table><colgroup span=2147483647><col span=-1><tr><td colspan=9999 rowspan=0>`,
		`<form><input size=99999999999><select><option><textarea rows=-1 cols=1e9></form>`,
		`<style><!-- p{} --></style><script>document.write("<p>")</script><noscript><p>a</noscript>`,
		"\ufeff<!DOCTYPE html PUBLIC \"-//W3C//DTD HTML 4.01 Transitional//EN\"><td>",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 64<<10 {
			t.Skip()
		}
		doc, err := ParseString(input, "http://example.org/dir/")
		if err != nil {
			// The only parse failure is the open element limit of the
			// tokenizer-level parser.
			if !strings.Contains(err.Error(), "open stack of elements") {
				t.Fatalf("unexpected error: %v", err)
			}
			return
		}
		checkTree(t, doc)
		m := doc.Metadata(nil)
		seen := map[string]bool{}
		for _, k := range m.Keywords {
			if seen[k] {
				t.Fatalf("duplicate keyword %q", k)
			}
			seen[k] = true
		}
		if len(m.Custom) != len(m.CustomNames) {
			t.Fatalf("%d custom names for %d values", len(m.CustomNames), len(m.Custom))
		}
		for _, e := range doc.Elements() {
			if n := e.Span(); n < 1 || n > MaxSpan {
				t.Fatalf("span %d", n)
			}
			if n := e.ColSpan(); n < 1 || n > MaxSpan {
				t.Fatalf("colspan %d", n)
			}
			if e.RowSpan() < 0 {
				t.Fatalf("rowspan %d", e.RowSpan())
			}
			if e.Kind() == KindSVG {
				checkXML(t, e.SVGMarkup())
			}
		}
	})
}

// checkTree verifies the links between the elements of a document.
func checkTree(t *testing.T, doc *Document) {
	t.Helper()
	if doc.Root == nil || doc.Root.ParentElement() != nil || doc.Elements()[0] != doc.Root {
		t.Fatal("bad root")
	}
	count := 0
	var walk func(e *Element)
	walk = func(e *Element) {
		if doc.Elements()[count] != e || doc.Element(e.Node()) != e {
			t.Fatalf("element %d out of document order", count)
		}
		count++
		for i, c := range e.Children() {
			if c.ParentElement() != e || c.Index() != i {
				t.Fatalf("child %d of <%s> has wrong parent or index", i, e.LocalName())
			}
		}
		for _, c := range e.Children() {
			walk(c)
		}
	}
	walk(doc.Root)
	if count != len(doc.Elements()) {
		t.Fatalf("%d elements reachable of %d", count, len(doc.Elements()))
	}
}

func checkXML(t *testing.T, markup string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(markup))
	for {
		_, err := d.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatalf("inline svg is not XML: %v\n%s", err, markup)
		}
	}
}

func FuzzParseEncoded(f *testing.F) {
	for _, seed := range []struct{ data, override, transport string }{
		{"<meta charset=iso-8859-2><p>\xe9", "", ""},
		{"\xff\xfe<\x00p\x00>\x00", "", ""},
		{"\x00\x00\xfe\xff\x00\x00\x00<", "", ""},
		{"<meta http-equiv=Content-Type content='text/html;charset=shift_jis'>\x82\xa0", "", ""},
		{"<p>\x80", "bogus", "iso-2022-kr"},
		{"<meta charset=replacement><p>x", "", ""},
		{"<p>\xf8\x88\x80", "x-user-defined", ""},
	} {
		f.Add([]byte(seed.data), seed.override, seed.transport)
	}
	f.Fuzz(func(t *testing.T, data []byte, override, transport string) {
		if len(data) > 64<<10 {
			t.Skip()
		}
		_, name, bom := DetectEncoding(data, override, transport)
		if name == "" || name == "replacement" || bom > len(data) {
			t.Fatalf("encoding %q, BOM %d", name, bom)
		}
		doc, err := Parse(bytes.NewReader(data), override, "", WithTransportEncoding(transport))
		if err != nil {
			if strings.Contains(err.Error(), "open stack of elements") {
				return
			}
			t.Fatalf("unexpected error: %v", err)
		}
		if doc.Encoding != name {
			t.Fatalf("decoded as %s, detected %s", doc.Encoding, name)
		}
		for _, e := range doc.Elements() {
			for _, a := range e.Node().Attr {
				if !utf8.ValidString(a.Val) {
					t.Fatalf("attribute not UTF-8: %q", a.Val)
				}
			}
		}
	})
}

func FuzzIntegerAttributes(f *testing.F) {
	for _, seed := range []string{"1", " \t-12px", "+0", "-0", "99999999999999999999999", "2147483648", "-2147483649", "x1", "", "  +", "0x10", "1e3", "\v1"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, ok := ParseInteger(s)
		if n < -math.MaxInt32 || n > math.MaxInt32 {
			t.Fatalf("%q -> %d, outside int32", s, n)
		}
		trimmed := strings.TrimLeft(s, asciiWhitespace)
		digits := strings.TrimLeft(trimmed, "+-")
		if len(trimmed)-len(digits) > 1 {
			digits = ""
		}
		end := 0
		for end < len(digits) && isDigit(digits[end]) {
			end++
		}
		if ok != (end > 0) {
			t.Fatalf("%q: ok = %v", s, ok)
		}
		if !ok {
			return
		}
		if v, err := strconv.ParseInt(digits[:end], 10, 64); err == nil && v <= math.MaxInt32 {
			if strings.HasPrefix(trimmed, "-") {
				v = -v
			}
			if int64(n) != v {
				t.Fatalf("%q -> %d, want %d", s, n, v)
			}
		}
		nn, nok := ParseNonNegativeInteger(s)
		if nok != (n >= 0) || nok && nn != n {
			t.Fatalf("%q: non-negative %d %v for %d", s, nn, nok, n)
		}
		if px, ok := MapToPixelLength(s); ok != nok || ok && px != strconv.Itoa(n)+"px" {
			t.Fatalf("%q: pixel length %q", s, px)
		}
	})
}

func FuzzDimensionAttributes(f *testing.F) {
	for _, seed := range []string{"100", " 50%", "1.5", "0", "0.0", ".5", "1.", "1e9", "-3", "9" + strings.Repeat("9", 400), "12.34.5%", "1\x00"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, ok := ParseDimensionValue(s)
		if !ok {
			if _, ok := MapToDimensionProperty(s); ok {
				t.Fatalf("%q: mapped without a value", s)
			}
			return
		}
		if math.IsNaN(d.Value) || math.IsInf(d.Value, 0) || d.Value < 0 || math.Signbit(d.Value) {
			t.Fatalf("%q -> %v", s, d.Value)
		}
		if d.Unit != "px" && d.Unit != "%" {
			t.Fatalf("%q: unit %q", s, d.Unit)
		}
		css := d.String()
		v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSuffix(css, "px"), "%"), 64)
		if err != nil || v != d.Value {
			t.Fatalf("%q -> %q does not round-trip", s, css)
		}
		if z, ok := MapToDimensionPropertyIgnoringZero(s); ok != (d.Value != 0) || ok && z != css {
			t.Fatalf("%q: ignoring zero %q %v", s, z, ok)
		}
	})
}

func FuzzLinkTypes(f *testing.F) {
	for _, seed := range []string{"stylesheet", "ATTACHMENT icon", "\tstyle\fsheet ", "attachment ", "ſtylesheet", ""} {
		f.Add(seed, "attachment")
	}
	f.Fuzz(func(t *testing.T, rel, linkType string) {
		doc, err := ParseString(`<link rel="`+strings.ReplaceAll(rel, `"`, "&quot;")+`">`, "")
		if err != nil {
			t.Skip()
		}
		var link *Element
		for _, e := range doc.Elements() {
			if e.LocalName() == "link" {
				link = e
			}
		}
		if link == nil {
			t.Skip()
		}
		want := false
		for _, token := range strings.FieldsFunc(link.Get("rel"), func(r rune) bool { return r < 0x80 && isASCIIWhitespace(byte(r)) }) {
			if asciiLower(token) == linkType {
				want = true
			}
		}
		if got := link.HasLinkType(linkType); got != want {
			t.Fatalf("rel %q has %q: %v, want %v", link.Get("rel"), linkType, got, want)
		}
	})
}

func FuzzMetaContent(f *testing.F) {
	for _, seed := range []struct{ name, content string }{
		{"keywords", "a, b ,,a,\tc"}, {"dcterms.created", "2024-02-30T25:00Z"}, {"dcterms.modified", " 2024-01-01T00:00:00.5+03:00 "},
		{"Author", ""}, {"DESCRIPTION", "d"}, {"x-custom", "v"}, {"dcterms.created", "2024-1-1"}, {"generator", "\x00"},
	} {
		f.Add(seed.name, seed.content)
	}
	f.Fuzz(func(t *testing.T, name, content string) {
		esc := func(s string) string { return strings.NewReplacer("&", "&amp;", `"`, "&quot;").Replace(s) }
		doc, err := ParseString(`<meta name="`+esc(name)+`" content="`+esc(content)+`"><meta name="`+esc(name)+`" content="second">`, "")
		if err != nil {
			t.Skip()
		}
		m := doc.Metadata(nil)
		var metaName string
		for _, e := range doc.Elements() {
			if e.LocalName() == "meta" {
				metaName = asciiLower(e.Get("name"))
				content = e.Get("content")
				break
			}
		}
		for _, date := range []*string{m.Created, m.Modified} {
			if date != nil && !w3cDate.MatchString(*date) {
				t.Fatalf("invalid date kept: %q", *date)
			}
		}
		switch metaName {
		case "keywords":
			for _, k := range m.Keywords {
				if k != strings.Trim(k, asciiWhitespace) || strings.Contains(k, ",") {
					t.Fatalf("keyword %q not split or trimmed", k)
				}
			}
		case "description":
			if m.Description == nil || *m.Description != content {
				t.Fatalf("description %v, want %q", m.Description, content)
			}
		case "author":
			if len(m.Authors) != 2 || m.Authors[0] != content {
				t.Fatalf("authors %q", m.Authors)
			}
		case "", "generator", "dcterms.created", "dcterms.modified":
		default:
			if m.Custom[metaName] != content || len(m.CustomNames) != 1 {
				t.Fatalf("custom %q = %q, want %q", metaName, m.Custom[metaName], content)
			}
		}
	})
}
