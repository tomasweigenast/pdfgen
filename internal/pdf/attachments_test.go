package pdf_test

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func checksum(data string) []byte {
	sum := md5.Sum([]byte(data))
	return []byte("<" + hex.EncodeToString(sum[:]) + ">")
}

// utf16Hex returns the hexadecimal text string of s the way a PDF file
// writes it.
func utf16Hex(s string) []byte {
	b := []byte{0xfe, 0xff}
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u>>8), byte(u))
	}
	return []byte(hex.EncodeToString(b))
}

func bytesAttachment(data, name, description string) pdf.Attachment {
	return pdf.Attachment{
		Open: func() (*urls.Source, error) {
			return urls.FromBytes([]byte(data), ""), nil
		},
		Name:        name,
		Description: description,
		Created:     time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC),
		Modified:    time.Date(2021, 6, 7, 8, 9, 10, 0, time.UTC),
	}
}

func assertContains(t *testing.T, out []byte, what ...[]byte) {
	t.Helper()
	for _, w := range what {
		if !bytes.Contains(out, w) {
			t.Errorf("PDF has no %q", w)
		}
	}
}

func assertLacks(t *testing.T, out []byte, what ...string) {
	t.Helper()
	for _, w := range what {
		if bytes.Contains(out, []byte(w)) {
			t.Errorf("PDF has %q", w)
		}
	}
}

func TestEmbeddedFilesOfLinksAndOptions(t *testing.T) {
	testutil.AssertNoLogs(t)
	dir := t.TempDir()
	absolute := filepath.Join(dir, "some_file.txt")
	absoluteData := "12345678"
	if err := os.WriteFile(absolute, []byte(absoluteData), 0o644); err != nil {
		t.Fatal(err)
	}
	relativeData := "abcdefgh"
	if err := os.WriteFile(filepath.Join(dir, "äöü.txt"), []byte(relativeData), 0o644); err != nil {
		t.Fatal(err)
	}

	out := writePDF(t, `
		<title>Test document</title>
		<meta charset="utf-8">
		<link
		  rel="attachment"
		  title="some file attachment äöü"
		  href="
		    data:,hi%20there
		  ">
		<link rel="attachment" href="`+urls.PathToURL(absolute)+`">
		<link rel="attachment" href="äöü.txt">
		<h1>Heading 1</h1>
		<h2>Heading 2</h2>`,
		pdf.Options{Attachments: []pdf.Attachment{
			bytesAttachment("oob attachment", "", "Hello"),
			bytesAttachment("raw URL", "", ""),
			bytesAttachment("file like obj", "", ""),
		}},
		boxtest.WithBaseURL(urls.PathToURL(dir)+"/"))

	assertContains(t, out,
		checksum("hi there"),
		[]byte("/F (attachment.bin)"),
		[]byte("/UF (attachment.bin)"),
		append([]byte("/Desc <"), append(utf16Hex("some file attachment äöü"), '>')...),
		[]byte(hex.EncodeToString(md5Sum(absoluteData))),
		[]byte("some_file.txt"),
		[]byte(hex.EncodeToString(md5Sum(relativeData))),
		checksum("oob attachment"),
		[]byte("/Desc (Hello)"),
		checksum("raw URL"),
		checksum("file like obj"),
		[]byte("/EmbeddedFiles"),
		[]byte("/Outlines"),
	)
}

func md5Sum(s string) []byte {
	sum := md5.Sum([]byte(s))
	return sum[:]
}

func TestEmbeddedFileEntries(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<title>Test</title>`, pdf.Options{Attachments: []pdf.Attachment{
		bytesAttachment("some data", "notes.txt", "Notes"),
	}})
	assertContains(t, out,
		[]byte("/Type /Filespec"),
		[]byte("/F (notes.txt)"),
		[]byte("/UF (notes.txt)"),
		[]byte("/Desc (Notes)"),
		[]byte("/Type /EmbeddedFile"),
		[]byte("/Subtype /text#2Fplain"),
		[]byte("/Size 9"),
		checksum("some data"),
		[]byte("/CreationDate (D:20200102030405Z)"),
		[]byte("/ModDate (D:20210607080910Z)"),
		[]byte("some data"),
	)
}

func TestEmbeddedFileWithoutDescriptionHasEmptyOne(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `<title>Test</title>`, pdf.Options{Attachments: []pdf.Attachment{
		bytesAttachment("x", "x.bin", ""),
	}})
	assertContains(t, out, []byte("/Desc ()"), []byte("/Subtype /application#2Foctet-stream"))
}

func TestEmbeddedFilesAreCompressedWhenTheFileIs(t *testing.T) {
	testutil.AssertNoLogs(t)
	data := strings.Repeat("compressible ", 200)
	doc := boxtest.FakeHTML(t, `<title>Test</title>`)
	var out bytes.Buffer
	err := pdf.NewDocument(doc.RenderPages(t), doc.HTML.Metadata(nil)).WritePDF(&out, pdf.Options{
		Attachments: []pdf.Attachment{bytesAttachment(data, "a.txt", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte(data)) {
		t.Error("the embedded file is not compressed")
	}
	assertContains(t, out.Bytes(), checksum(data), []byte("/Filter /FlateDecode"))
}

func TestAttachmentsOfData(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
		<title>Test document 2</title>
		<meta charset="utf-8">
		<link rel="attachment" href="data:,some data">`, pdf.Options{})
	assertContains(t, out, checksum("some data"), []byte("EmbeddedFiles"))
}

func TestAttachmentsOfDataWithAnchor(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
		<title>Test document 2</title>
		<meta charset="utf-8">
		<link rel="attachment" href="data:,some data">
		<h1 id="title">Title</h1>
		<a href="#title">example</a>`, pdf.Options{})
	assertContains(t, out, checksum("some data"), []byte("EmbeddedFiles"))
}

func TestAttachmentWithoutHref(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	out := writePDF(t, `
		<title>Test document 2</title>
		<meta charset="utf-8">
		<link rel="attachment">`, pdf.Options{})
	assertLacks(t, out, "Names", "Outlines")
	if lines := logs.Lines(); len(lines) != 1 || !strings.Contains(lines[0], "Missing href") {
		t.Errorf("logs = %q, want one about the missing href", lines)
	}
}

func TestDocumentWithoutAttachments(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
		<title>Test document 3</title>
		<meta charset="utf-8">
		<h1>Heading</h1>`, pdf.Options{})
	assertLacks(t, out, "Names")
	assertContains(t, out, []byte("Outlines"))
}

func TestEmptyDocumentWithoutAttachments(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
		<title>Test document 3</title>
		<meta charset="utf-8">`, pdf.Options{})
	assertLacks(t, out, "Names", "Outlines")
}

func TestUnreadableAttachmentIsSkipped(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	missing := urls.PathToURL(filepath.Join(t.TempDir(), "missing.txt"))
	out := writePDF(t, `
		<title>Test</title>
		<link rel="attachment" href="`+missing+`">
		<link rel="attachment" href="data:,kept">`, pdf.Options{})
	assertContains(t, out, checksum("kept"))
	assertLacks(t, out, "missing.txt")
	var failed int
	for _, line := range logs.Lines() {
		if strings.Contains(line, "Failed to load attachment") {
			failed++
		}
	}
	if failed != 1 {
		t.Errorf("logs = %q, want one failure to load the attachment", logs.Lines())
	}
}

func TestAttachmentLinkAnnotation(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
		<title>Test document</title>
		<meta charset="utf-8">
		<a
		  download="test.txt"
		  rel="attachment"
		  href="data:,some data"
		>A link that lets you download an attachment</a>`, pdf.Options{})
	assertContains(t, out, checksum("some data"), []byte("/FileAttachment"), []byte("test.txt"))
	assertLacks(t, out, "/EmbeddedFiles")
}

func TestAttachmentLinkAnnotationOfBase64Data(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
		<title>Test document</title>
		<meta charset="utf-8">
		<a
		  rel="attachment"
		  href="data:text/plain;base64,c3VwZXI="
		  download>A link that lets you download an attachment</a>`, pdf.Options{})
	assertContains(t, out, checksum("super"), []byte("/FileAttachment"), []byte("attachment.bin"))
	assertLacks(t, out, "/EmbeddedFiles", "c3VwZXI=")
}

func TestRepeatedAttachmentLinksEmbedTheFileOnce(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, `
		<style>@page { size: 100px 40px; margin: 0 } body { font-size: 10px; width: 30px }</style>
		<a rel=attachment href="data:,some data" download="a.txt">A link split into many lines</a>
		<a rel=attachment href="data:,some data" download="a.txt">again</a>`, pdf.Options{})
	if n := bytes.Count(out, []byte("/Type /Filespec")); n != 1 {
		t.Errorf("%d file specifications, want 1", n)
	}
	if n := bytes.Count(out, []byte("/FileAttachment")); n < 2 {
		t.Errorf("%d file attachment annotations, want at least 2", n)
	}
}

func TestUnreadableAttachmentLinkHasNoAnnotation(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	missing := urls.PathToURL(filepath.Join(t.TempDir(), "missing.txt"))
	out := writePDF(t, `<a rel=attachment href="`+missing+`">x</a>`, pdf.Options{})
	assertLacks(t, out, "/FileAttachment", "/Filespec")
	if len(logs.Lines()) == 0 {
		t.Error("nothing logged")
	}
}
