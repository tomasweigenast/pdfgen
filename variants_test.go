package pdfgen_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestDefaultRDFMetadataOfPDFAFile(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc := docRender(t, fakeHTML(t, `<body>test</body>`), pdfgen.Options{})
	var out bytes.Buffer
	err := doc.WritePDF(&out, pdfgen.Options{
		PDFVariant: "pdf/a-3b", PDFIdentifier: []byte("example-bytes"), UncompressedPDF: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), []byte(`<rdf:RDF xmlns:pdf="http://ns.adobe.com/pdf/1.3/"`)) {
		t.Error("PDF has no RDF metadata")
	}
}

func TestXMPMetadataIsWrittenByVariants(t *testing.T) {
	testutil.AssertNoLogs(t)
	path := filepath.Join(t.TempDir(), "meta.xmp")
	if err := os.WriteFile(path, []byte("<x:custom/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := docRender(t, fakeHTML(t, `<html lang=en>abc`), pdfgen.Options{})
	doc.Metadata.XMPFragments = [][]byte{[]byte("<x:inline/>")}
	//lint:ignore SA1019 the deprecated field is still written, after the new one.
	doc.Metadata.XMPMetadata = [][]byte{[]byte("<x:old/>")}
	for _, variant := range []string{"pdf/a-2b", "pdf/ua-1", "pdf/x-3"} {
		var out bytes.Buffer
		err := doc.WritePDF(&out, pdfgen.Options{PDFVariant: pdfgen.PDFVariant(variant), UncompressedPDF: true, XMPMetadata: []string{path}})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(out.Bytes(), []byte("</rdf:RDF>\n<x:inline/>\n<x:old/>\n<x:custom/>\n</x:xmpmeta>")) {
			t.Errorf("%s: the XMP metadata packet does not end with the fragments", variant)
		}
	}
}

func TestPDFVariantSetsTheDefaultsOfTheOptions(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := fakeHTML(t, `<html lang=en>test`)
	out := writeFakePDF(t, h, pdfgen.Options{PDFVariant: "pdf/a-1a"})
	for _, want := range []string{"%PDF-1.4\n", "/StructTreeRoot", "/GTS_PDFA1", `pdfaid:conformance="A"`} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
	out = writeFakePDF(t, h, pdfgen.Options{PDFVariant: "pdf/a-1a", PDFVersion: "1.7", OutputIntent: "--none"})
	if !bytes.HasPrefix(out, []byte("%PDF-1.7\n")) || bytes.Contains(out, []byte("/OutputIntents")) {
		t.Error("the variant replaces the options given")
	}
}

func TestInvalidPDFVariant(t *testing.T) {
	h := fakeHTML(t, `test`)
	want := `invalid PDF variant "pdf/a-5": choose from pdf/a-1b, pdf/a-2b, `
	if _, err := h.Render(pdfgen.Options{PDFVariant: "pdf/a-5"}); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("Render error = %v, want %q", err, want)
	}
	doc := docRender(t, h, pdfgen.Options{})
	var out bytes.Buffer
	if err := doc.WritePDF(&out, pdfgen.Options{PDFVariant: "pdf/a-5"}); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("WritePDF error = %v, want %q", err, want)
	}
	if out.Len() != 0 {
		t.Errorf("WritePDF wrote %d bytes before failing", out.Len())
	}
}

func TestEveryPDFVariantIsWritten(t *testing.T) {
	h := fakeHTML(t, `<html lang=en><title>t</title><p id=a>test <a href="#a">link</a>`)
	for _, variant := range []string{
		"pdf/a-1b", "pdf/a-2b", "pdf/a-3b", "pdf/a-2u", "pdf/a-3u", "pdf/a-4u", "pdf/a-1a", "pdf/a-2a",
		"pdf/a-3a", "pdf/a-4e", "pdf/a-4f", "pdf/ua-1", "pdf/ua-2", "pdf/x-1a", "pdf/x-3", "pdf/x-4",
		"pdf/x-5g", "debug",
	} {
		t.Run(variant, func(t *testing.T) {
			if variant == "pdf/a-4f" {
				// The file has no attachment, which the variant warns about.
				logs := testutil.CaptureLogs(t)
				t.Cleanup(func() {
					if n := len(logs.Warnings()); n != 2 {
						t.Errorf("%d warnings, want 2 (one per write)", n)
					}
				})
			} else {
				testutil.AssertNoLogs(t)
			}
			for _, uncompressed := range []bool{false, true} {
				var out bytes.Buffer
				if err := h.WritePDF(&out, pdfgen.Options{PDFVariant: pdfgen.PDFVariant(variant), UncompressedPDF: uncompressed}); err != nil {
					t.Fatal(err)
				}
				parsePDF(t, out.Bytes())
			}
		})
	}
}
