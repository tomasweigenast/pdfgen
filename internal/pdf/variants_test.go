package pdf_test

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func TestPDFAAttachments(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<title>test</title><link rel="attachment" href="data:,hi"><body>test`,
		pdf.Options{Variant: "pdf/a-3b", Identifier: []byte("example-bytes")})
	if n := bytes.Count(out, []byte("AFRelationship")); n != 1 {
		t.Errorf("PDF has %d AFRelationship entries, want 1", n)
	}
	if !regexp.MustCompile(`/AF \[\d+ \d+ R\]`).Match(out) {
		t.Error("catalog has no /AF array")
	}
}

func TestPDFUA2NamespaceType(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<html lang="en"><body>abc`, pdf.Options{Variant: "pdf/ua-2"})
	if !bytes.Contains(out, []byte("/Type /Namespace")) {
		t.Error("PDF has no namespace")
	}
}

func pdfAttachment(data, name string) pdf.Attachment {
	a := bytesAttachment(data, name, "")
	a.Open = func() (*urls.Source, error) {
		src := urls.FromBytes([]byte(data), "")
		if strings.HasSuffix(name, ".pdf") {
			src.MIMEType = "application/pdf"
		}
		return src, nil
	}
	return a
}

func TestPDFAAttachmentsByPart(t *testing.T) {
	testutil.AssertNoLogs(t)
	const source = `<link rel="attachment" href="data:,linked"><a rel="attachment" href="data:,annotated">x</a>`
	attachments := []pdf.Attachment{pdfAttachment("%PDF-1.7", "a.pdf"), pdfAttachment("text", "b.txt")}
	write := func(variant string) []byte {
		return writePDF(t, source, pdf.Options{Variant: variant, Attachments: attachments,
			AttachmentRelationships: []string{"Data", "Source"}})
	}

	out := write("pdf/a-1b")
	assertLacks(t, out, "/EmbeddedFiles", "/EF ", "/AF ", "AFRelationship")
	if n := bytes.Count(out, []byte("/Type /Filespec")); n != 4 {
		t.Errorf("PDF/A-1 has %d file specifications, want 4", n)
	}

	out = write("pdf/a-2b")
	assertContains(t, out, []byte("/EmbeddedFiles"))
	if n := bytes.Count(out, []byte("/EF ")); n != 1 {
		t.Errorf("PDF/A-2 embeds %d files, want only the PDF file", n)
	}
	assertLacks(t, out, "/AF ", "AFRelationship")

	out = write("pdf/a-3b")
	if n := bytes.Count(out, []byte("/EF ")); n != 4 {
		t.Errorf("PDF/A-3 embeds %d files, want 4", n)
	}
	for relationship, want := range map[string]int{"Data": 1, "Source": 1, "Unspecified": 2} {
		if n := bytes.Count(out, []byte("/AFRelationship /"+relationship)); n != want {
			t.Errorf("PDF/A-3 has %d %s relationships, want %d", n, relationship, want)
		}
	}
	if !regexp.MustCompile(`/AF \[\d+ 0 R \d+ 0 R \d+ 0 R \d+ 0 R\]`).Match(out) {
		t.Error("catalog does not list the 4 associated files")
	}
}

func TestPDFAAnnotationsArePrinted(t *testing.T) {
	testutil.AssertNoLogs(t)
	const source = `<a href="https://example.com">link</a><a rel="attachment" href="data:,x">file</a>`
	out := writePDF(t, source, pdf.Options{})
	assertLacks(t, out, "/F 4")
	out = writePDF(t, source, pdf.Options{Variant: "pdf/a-3b"})
	if n := bytes.Count(out, []byte("/F 4")); n != 2 {
		t.Errorf("PDF/A has %d printed annotations, want 2", n)
	}
}

// metadataStream returns the XMP metadata stream of out, inflated when it is
// compressed, and whether it was.
func metadataStream(t *testing.T, out []byte) (data []byte, compressed bool) {
	t.Helper()
	m := regexp.MustCompile(`(?s)/Type /Metadata/Subtype /XML(.*?)>>\nstream\n`).FindSubmatchIndex(out)
	if m == nil {
		t.Fatal("PDF has no metadata stream")
	}
	compressed = bytes.Contains(out[m[2]:m[3]], []byte("/FlateDecode"))
	rest := out[m[1]:]
	data = rest[:bytes.Index(rest, []byte("\nendstream"))]
	if compressed {
		r, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if data, err = io.ReadAll(r); err != nil {
			t.Fatal(err)
		}
	}
	return data, compressed
}

func TestVariantIdentificationMetadata(t *testing.T) {
	testutil.AssertNoLogs(t)
	tests := []struct {
		variant, version string
		want, absent     []string
		info             bool
	}{
		{"pdf/a-1b", "1.4", []string{`pdfaid:part="1" pdfaid:conformance="B"`}, []string{"pdfaid:rev"}, true},
		{"pdf/a-2u", "1.7", []string{`pdfaid:part="2" pdfaid:conformance="U"`}, []string{"pdfaid:rev"}, true},
		{"pdf/a-3a", "1.7", []string{`pdfaid:part="3" pdfaid:conformance="A"`}, nil, true},
		{"pdf/a-4f", "2.0", []string{`pdfaid:part="4" pdfaid:conformance="F"`, "<pdfaid:rev>2020</pdfaid:rev>"}, nil, false},
		{"pdf/ua-1", "1.7", []string{`pdfuaid:part="1" />`}, []string{"pdfuaid:conformance", "pdfuaid:rev"}, true},
		{"pdf/ua-2", "2.0", []string{`pdfuaid:part="2" pdfuaid:conformance="PDF/UA-2"`, "<pdfuaid:rev>2024</pdfuaid:rev>"}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.variant, func(t *testing.T) {
			opts := pdf.Options{Variant: tt.variant}
			if tt.variant == "pdf/a-4f" {
				opts.Attachments = []pdf.Attachment{bytesAttachment("data", "a.txt", "")}
			}
			out := writePDF(t, `<html lang=en><title>Title</title>test`, opts)
			if !bytes.HasPrefix(out, []byte("%PDF-"+tt.version+"\n")) {
				t.Errorf("header is %q, want version %s", out[:8], tt.version)
			}
			xmp, _ := metadataStream(t, out)
			for _, w := range append(tt.want, "<rdf:li xml:lang=\"x-default\">Title</rdf:li>") {
				if !bytes.Contains(xmp, []byte(w)) {
					t.Errorf("XMP has no %q", w)
				}
			}
			for _, w := range tt.absent {
				if bytes.Contains(xmp, []byte(w)) {
					t.Errorf("XMP has %q", w)
				}
			}
			if got := bytes.Contains(out, []byte("/Producer")); got != tt.info {
				t.Errorf("information dictionary written: %v, want %v", got, tt.info)
			}
			if !bytes.Contains(out, []byte("/Metadata ")) {
				t.Error("catalog has no metadata")
			}
		})
	}
}

func TestVariantsSetTheirOutputIntent(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `test`, pdf.Options{Variant: "pdf/a-2b"})
	assertContains(t, out, []byte("/S /GTS_PDFA1"), []byte("sRGB"))
	out = writePDF(t, `<html lang=en>test`, pdf.Options{Variant: "pdf/ua-1"})
	assertLacks(t, out, "/OutputIntents")
	out = writePDF(t, cmykProfileStyle+`test`, pdf.Options{Variant: "pdf/x-4"})
	assertContains(t, out, []byte("/S /GTS_PDFX"), []byte("/N 4"))
	out = writePDF(t, `test`, pdf.Options{Variant: "pdf/a-2b", OutputIntent: "device-cmyk"})
	assertLacks(t, out, "/OutputIntents")
}

func TestPDFA1MetadataIsNotCompressed(t *testing.T) {
	testutil.AssertNoLogs(t)
	for variant, want := range map[string]bool{"pdf/a-1b": false, "pdf/a-2b": true, "pdf/ua-1": true} {
		doc := renderDocument(t, `<html lang=en>test`)
		var out bytes.Buffer
		if err := doc.WritePDF(&out, pdf.Options{Variant: variant}); err != nil {
			t.Fatal(err)
		}
		if _, compressed := metadataStream(t, out.Bytes()); compressed != want {
			t.Errorf("%s: metadata compressed: %v, want %v", variant, compressed, want)
		}
	}
}

func TestPDFAVariantsOfLevelATagTheContent(t *testing.T) {
	testutil.AssertNoLogs(t)
	for variant, tagged := range map[string]bool{"pdf/a-1a": true, "pdf/a-1b": false, "pdf/ua-2": true, "pdf/x-3": false} {
		out := writePDF(t, `<html lang=en>test`, pdf.Options{Variant: variant})
		if got := bytes.Contains(out, []byte("/StructTreeRoot")); got != tagged {
			t.Errorf("%s: tagged %v, want %v", variant, got, tagged)
		}
	}
}

func TestPDFXVariants(t *testing.T) {
	testutil.AssertNoLogs(t)
	now := time.Date(2024, 5, 6, 7, 8, 9, 0, time.FixedZone("", -3*3600))
	tests := []struct {
		variant, version, conformance string
		info                          bool
	}{
		{"pdf/x-1a", "1.4", "PDF/X-1a:2003", true},
		{"pdf/x-3", "1.4", "PDF/X-3:2003", true},
		{"pdf/x-4", "1.6", "PDF/X-4", false},
		{"pdf/x-5g", "1.6", "PDF/X-5g", false},
	}
	for _, tt := range tests {
		t.Run(tt.variant, func(t *testing.T) {
			out := writePDF(t, `test`, pdf.Options{Variant: tt.variant, Now: func() time.Time { return now }})
			if !bytes.HasPrefix(out, []byte("%PDF-"+tt.version+"\n")) {
				t.Errorf("header is %q, want version %s", out[:8], tt.version)
			}
			info := []string{"/GTS_PDFXVersion (" + tt.conformance + ")", "/GTS_PDFXConformance (" + tt.conformance + ")"}
			for _, w := range info {
				if got := bytes.Contains(out, []byte(w)); got != tt.info {
					t.Errorf("information dictionary has %q: %v, want %v", w, got, tt.info)
				}
			}
			assertContains(t, out, []byte("/Trapped /False"),
				[]byte("/ModDate (D:20240506070809-03'00')"), []byte("/CreationDate (D:20240506070809-03'00')"))
			xmp, _ := metadataStream(t, out)
			want := []string{
				"<pdfxid:GTS_PDFXVersion>" + tt.conformance + "</pdfxid:GTS_PDFXVersion>",
				"<pdfx:GTS_PDFXVersion>" + tt.conformance + "</pdfx:GTS_PDFXVersion>",
				"<pdfx:GTS_PDFXConformance>" + tt.conformance + "</pdfx:GTS_PDFXConformance>",
				"<pdf:Trapped>False</pdf:Trapped>",
				"<xmp:CreateDate>2024-05-06T07:08:09-03:00</xmp:CreateDate>",
				"<xmp:ModifyDate>2024-05-06T07:08:09-03:00</xmp:ModifyDate>",
			}
			if tt.info {
				want = append(want, `pdfxid:part="`+tt.variant[6:7]+`"`)
			} else {
				want = append(want, "<xmp:MetadataDate>2024-05-06T07:08:09-03:00</xmp:MetadataDate>",
					"<xmpMM:DocumentID>xmp.did:", "<xmpMM:RenditionClass>proof:pdf</xmpMM:RenditionClass>",
					"<xmpMM:VersionID>1</xmpMM:VersionID>")
				if bytes.Contains(xmp, []byte("pdfxid:part")) {
					t.Error("XMP has a part")
				}
			}
			for _, w := range want {
				if !bytes.Contains(xmp, []byte(w)) {
					t.Errorf("XMP has no %q", w)
				}
			}
		})
	}
}

func TestPDFXKeepsTheDatesOfTheDocument(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<meta name=dcterms.created content=2020-01-02>
		<meta name=dcterms.modified content=2021-03-04T05:06Z>test`, pdf.Options{Variant: "pdf/x-4"})
	assertContains(t, out, []byte("/CreationDate (D:20200102)"), []byte("/ModDate (D:20210304050600Z)"))
	xmp, _ := metadataStream(t, out)
	for _, w := range []string{"<xmp:MetadataDate>2021-03-04T05:06Z</xmp:MetadataDate>",
		"<xmp:CreateDate>2020-01-02</xmp:CreateDate>"} {
		if !bytes.Contains(xmp, []byte(w)) {
			t.Errorf("XMP has no %q", w)
		}
	}
	if n := bytes.Count(out, []byte("/ModDate")); n != 1 {
		t.Errorf("PDF has %d modification dates, want 1", n)
	}
}

func TestPDFXDocumentIDIsReproducible(t *testing.T) {
	testutil.AssertNoLogs(t)
	now := func() time.Time { return time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC) }
	documentID := regexp.MustCompile(`<xmpMM:DocumentID>xmp.did:[0-9a-f-]{36}</xmpMM:DocumentID>`)
	write := func(source string) []byte {
		out := writePDF(t, source, pdf.Options{Variant: "pdf/x-4", Now: now})
		xmp, _ := metadataStream(t, out)
		id := documentID.Find(xmp)
		if id == nil {
			t.Fatal("XMP has no document identifier")
		}
		return id
	}
	first := write(`<title>A</title>test`)
	if second := write(`<title>A</title>test`); !bytes.Equal(first, second) {
		t.Errorf("the same document has the identifiers %s and %s", first, second)
	}
	if other := write(`<title>B</title>test`); bytes.Equal(first, other) {
		t.Error("documents of different titles have the same identifier")
	}
}

func TestPDFX4MetadataIsNotCompressed(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc := renderDocument(t, `test`)
	for variant, want := range map[string]bool{"pdf/x-3": true, "pdf/x-4": false} {
		var out bytes.Buffer
		if err := doc.WritePDF(&out, pdf.Options{Variant: variant}); err != nil {
			t.Fatal(err)
		}
		if _, compressed := metadataStream(t, out.Bytes()); compressed != want {
			t.Errorf("%s: metadata compressed: %v, want %v", variant, compressed, want)
		}
	}
}

func TestDebugVariantShowsNamedDestinations(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<style>@page { size: 100px } p { margin: 0; height: 10px }</style>
		<p id=b>b</p><p id=a>a</p><a href="#a">link</a>`, pdf.Options{Variant: "debug"})
	re := regexp.MustCompile(`/Type /Annot/Subtype /Link/Rect \[(.*?)\]/BS <</W 0>>/P \d+ 0 R/T \((\w)\)/Dest \((\w)\)`)
	matches := re.FindAllSubmatch(out, -1)
	if len(matches) != 2 {
		t.Fatalf("PDF has %d debug links, want 2", len(matches))
	}
	for i, want := range []struct{ name, rect string }{{"a", "0 67.5 75 60"}, {"b", "0 75 75 67.5"}} {
		m := matches[i]
		if string(m[2]) != want.name || string(m[3]) != want.name || string(m[1]) != want.rect {
			t.Errorf("debug link %d = %s %q -> %s, want %s %q", i, m[2], m[1], m[3], want.name, want.rect)
		}
	}
	if !regexp.MustCompile(`/Annots \[\d+ 0 R \d+ 0 R \d+ 0 R\]`).Match(out) {
		t.Error("the page does not list the link and the debug links")
	}
}

func TestUnknownVariantIsAnError(t *testing.T) {
	doc := renderDocument(t, `test`)
	err := doc.WritePDF(io.Discard, pdf.Options{Variant: "pdf/a-9"})
	if err == nil || !strings.Contains(err.Error(), `unknown PDF variant "pdf/a-9"`) {
		t.Errorf("error = %v", err)
	}
}

// renderDocument renders source as a document to write.
func renderDocument(t *testing.T, source string) *pdf.Document {
	t.Helper()
	doc := boxtest.FakeHTML(t, source)
	pdfDoc := pdf.NewDocument(doc.RenderPages(t), doc.HTML.Metadata(nil))
	pdfDoc.ColorProfiles = doc.ColorProfiles
	return pdfDoc
}

func TestDebugVariantNamesDestinationAfterElementID(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<div id="lipsum">abc</div>`, pdf.Options{Variant: "debug"})
	for _, want := range []string{"/T (lipsum)", "/Dest (lipsum)"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("PDF lacks %q", want)
		}
	}
}
