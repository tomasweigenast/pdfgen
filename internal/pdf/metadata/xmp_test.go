package metadata

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// pdfA3b identifies PDF/A-3b in the XMP packet.
var pdfA3b = &Identification{Attributes: []Property{{"pdfaid:part", "3"}, {"pdfaid:conformance", "B"}}}

func metadataOf(t *testing.T, markup string) *html.Metadata {
	t.Helper()
	doc, err := html.ParseString(markup, "")
	if err != nil {
		t.Fatal(err)
	}
	return doc.Metadata(nil)
}

// writeXMP writes a file holding the XMP packet p, uncompressed.
func writeXMP(t *testing.T, p Packet) []byte {
	t.Helper()
	file := writer.New()
	AddXMP(file, p, false)
	var out bytes.Buffer
	if err := file.Write(&out, writer.WriteOptions{Identifier: []byte("example-bytes")}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestDefaultRDFMetadata(t *testing.T) {
	testutil.AssertNoLogs(t)
	m := metadataOf(t, `<body>test</body>`)
	m.Title = nil
	out := writeXMP(t, Packet{Metadata: m, Identification: pdfA3b})
	if want := `<rdf:RDF xmlns:pdf="http://ns.adobe.com/pdf/1.3/"`; !bytes.Contains(out, []byte(want)) {
		t.Errorf("PDF has no %q:\n%s", want, out)
	}
}

func TestCustomRDFMetadata(t *testing.T) {
	testutil.AssertNoLogs(t)
	m := metadataOf(t, `<body>test</body>`)
	m.Title = nil
	out := writeXMP(t, Packet{Metadata: m, Identification: pdfA3b, RDF: []byte("TEST_METADATA")})
	if !bytes.Contains(out, []byte("TEST_METADATA")) {
		t.Errorf("PDF has no custom RDF metadata:\n%s", out)
	}
}

func TestRDFMetadata(t *testing.T) {
	str := func(s string) *string { return &s }
	const (
		rdf    = `xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"`
		pdf    = `xmlns:pdf="http://ns.adobe.com/pdf/1.3/"`
		pdfaid = `xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/"`
		pdfx   = `xmlns:pdfx="http://ns.adobe.com/pdfx/1.3/"`
		pdfxid = `xmlns:pdfxid="http://www.npes.org/pdfx/ns/id/"`
		xmpNS  = `xmlns:xmp="http://ns.adobe.com/xap/1.0/"`
	)
	producerDescription := `<rdf:Description rdf:about="" pdf:Producer="` + producer() + `" />`
	tests := []struct {
		name string
		m    *html.Metadata
		id   *Identification
		want string
	}{
		{
			name: "no metadata",
			want: `<rdf:RDF ` + pdf + ` ` + rdf + `>` + producerDescription + `</rdf:RDF>`,
		},
		{
			name: "identification",
			m:    &html.Metadata{},
			id:   pdfA3b,
			want: `<rdf:RDF ` + pdf + ` ` + pdfaid + ` ` + rdf + `>` +
				`<rdf:Description rdf:about="" pdfaid:part="3" pdfaid:conformance="B" />` +
				producerDescription + `</rdf:RDF>`,
		},
		{
			name: "every field",
			m: &html.Metadata{
				Title:       str("T <&> \"q\"\n\tx"),
				Authors:     []string{"A & B", "C"},
				Description: str("d"),
				Keywords:    []string{"k1", "k2"},
				Generator:   str("g"),
				Created:     str("2011-04"),
				Modified:    str("2013-01-02T03:04Z"),
				Lang:        str("en"),
			},
			id: &Identification{
				Attributes: []Property{{"pdfaid:part", "4"}, {"pdfaid:conformance", "U"}},
				Elements:   []Property{{"pdfaid:rev", "2020"}},
			},
			want: `<rdf:RDF xmlns:dc="http://purl.org/dc/elements/1.1/" ` + pdf + ` ` + pdfaid + ` ` + rdf + ` ` + xmpNS + `>` +
				`<rdf:Description rdf:about="" pdfaid:part="4" pdfaid:conformance="U"><pdfaid:rev>2020</pdfaid:rev></rdf:Description>` +
				producerDescription +
				`<rdf:Description rdf:about=""><dc:title><rdf:Alt><rdf:li xml:lang="x-default">T &lt;&amp;&gt; "q"` + "\n\t" + `x</rdf:li></rdf:Alt></dc:title></rdf:Description>` +
				`<rdf:Description rdf:about=""><dc:creator><rdf:Seq><rdf:li>A &amp; B</rdf:li><rdf:li>C</rdf:li></rdf:Seq></dc:creator></rdf:Description>` +
				`<rdf:Description rdf:about=""><dc:description><rdf:Alt><rdf:li xml:lang="x-default">d</rdf:li></rdf:Alt></dc:description></rdf:Description>` +
				`<rdf:Description rdf:about=""><pdf:Keywords>k1, k2</pdf:Keywords></rdf:Description>` +
				`<rdf:Description rdf:about=""><xmp:CreatorTool>g</xmp:CreatorTool></rdf:Description>` +
				`<rdf:Description rdf:about=""><xmp:CreateDate>2011-04</xmp:CreateDate></rdf:Description>` +
				`<rdf:Description rdf:about=""><xmp:ModifyDate>2013-01-02T03:04Z</xmp:ModifyDate></rdf:Description>` +
				`</rdf:RDF>`,
		},
		{
			name: "identification elements only",
			m:    &html.Metadata{Modified: str("2020-01-01")},
			id: &Identification{Elements: []Property{
				{"pdfxid:GTS_PDFXVersion", "PDF/X-4"},
				{"pdfx:GTS_PDFXVersion", "PDF/X-4"},
				{"pdfx:GTS_PDFXConformance", "PDF/X-4"},
				{"pdf:Trapped", "False"},
			}},
			want: `<rdf:RDF ` + pdf + ` ` + pdfx + ` ` + pdfxid + ` ` + rdf + ` ` + xmpNS + `>` +
				`<rdf:Description rdf:about=""><pdfxid:GTS_PDFXVersion>PDF/X-4</pdfxid:GTS_PDFXVersion>` +
				`<pdfx:GTS_PDFXVersion>PDF/X-4</pdfx:GTS_PDFXVersion>` +
				`<pdfx:GTS_PDFXConformance>PDF/X-4</pdfx:GTS_PDFXConformance>` +
				`<pdf:Trapped>False</pdf:Trapped></rdf:Description>` +
				producerDescription +
				`<rdf:Description rdf:about=""><xmp:ModifyDate>2020-01-01</xmp:ModifyDate></rdf:Description>` +
				`</rdf:RDF>`,
		},
		{
			name: "empty values",
			m:    &html.Metadata{Title: str(""), Authors: []string{""}, Generator: str("")},
			want: `<rdf:RDF xmlns:dc="http://purl.org/dc/elements/1.1/" ` + pdf + ` ` + rdf + `>` + producerDescription +
				`<rdf:Description rdf:about=""><dc:creator><rdf:Seq><rdf:li /></rdf:Seq></dc:creator></rdf:Description>` +
				`</rdf:RDF>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(RDF(tt.m, tt.id)); got != tt.want {
				t.Errorf("RDF =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestXMPPacket(t *testing.T) {
	file := writer.New()
	AddXMP(file, Packet{RDF: []byte("<rdf/>"), Extra: [][]byte{[]byte("<a/>"), []byte("<b/>")}}, true)
	ref, ok := file.Catalog().Get("Metadata")
	if !ok {
		t.Fatal("no /Metadata in the catalog")
	}
	obj, _ := file.Object(ref.(writer.Ref))
	s, ok := obj.(*writer.Stream)
	if !ok {
		t.Fatalf("/Metadata is %T, want a stream", obj)
	}
	want := strings.Join([]string{
		`<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>`,
		`<x:xmpmeta xmlns:x="adobe:ns:meta/">`,
		`<rdf/>`,
		`<a/>`,
		`<b/>`,
		`</x:xmpmeta>`,
		`<?xpacket end="r"?>`,
	}, "\n")
	if string(s.Data) != want {
		t.Errorf("packet =\n%s\nwant\n%s", s.Data, want)
	}
	if typ, _ := s.Dict.Get("Type"); typ != writer.Name("Metadata") {
		t.Errorf("/Type = %v, want /Metadata", typ)
	}
	if subtype, _ := s.Dict.Get("Subtype"); subtype != writer.Name("XML") {
		t.Errorf("/Subtype = %v, want /XML", subtype)
	}
	if s.Compress == nil || !*s.Compress {
		t.Error("the packet is not compressed")
	}
}
