package pdfgen_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

func TestFullFontsAndHintingReachTheFontRegistry(t *testing.T) {
	testutil.AssertNoLogs(t)
	t.Run("full fonts", func(t *testing.T) {
		font, err := os.ReadFile(testutil.ResourcePath(t, "testfont.otf"))
		if err != nil {
			t.Fatal(err)
		}
		h := fakeHTML(t, `<p style="font-family: testfont">abc`)
		if out := writeFakePDF(t, h, pdfgen.Options{}); bytes.Contains(out, font) {
			t.Error("the font is embedded whole without FullFonts")
		}
		if out := writeFakePDF(t, h, pdfgen.Options{FullFonts: true}); !bytes.Contains(out, font) {
			t.Error("the font is not embedded whole with FullFonts")
		}
	})

	t.Run("hinting", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"hinted.ttf": string(hintedFont(t))})
		h := fromString(t, `<style>
			@font-face { font-family: hinted; src: url(hinted.ttf) }
			body { font-family: hinted }
		</style>A`, pdfgen.WithBaseURL(dir+"/"))
		fonts := pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())
		if out := render(t, h, pdfgen.Options{UncompressedPDF: true, FontConfig: fonts}); bytes.Contains(out, []byte("fpgm")) {
			t.Error("the font program keeps its hinting without Hinting")
		}
		if out := render(t, h, pdfgen.Options{UncompressedPDF: true, FontConfig: fonts, Hinting: true}); !bytes.Contains(out, []byte("fpgm")) {
			t.Error("the font program loses its hinting with Hinting")
		}
	})
}

func hintedFont(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(testutil.ResourcePath(t, "colr-shared-paints.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string][]byte{"fpgm": {0xb0, 0x00, 0x21}} // PUSHB[0] 0, POP
	numTables := int(binary.BigEndian.Uint16(data[4:]))
	for i := 0; i < numTables; i++ {
		record := data[12+16*i:]
		tag := string(record[:4])
		offset, length := binary.BigEndian.Uint32(record[8:]), binary.BigEndian.Uint32(record[12:])
		if tag != "COLR" && tag != "CPAL" {
			tables[tag] = data[offset : offset+length]
		}
	}
	tags := make([]string, 0, len(tables))
	for tag := range tables {
		tags = append(tags, tag)
	}
	sort.Strings(tags)

	out := binary.BigEndian.AppendUint32(nil, 0x00010000)
	out = binary.BigEndian.AppendUint16(out, uint16(len(tags)))
	out = append(out, 0, 0, 0, 0, 0, 0) // search fields, unused by readers
	offset := 12 + 16*len(tags)
	var body []byte
	for _, tag := range tags {
		table := tables[tag]
		out = append(out, tag...)
		out = binary.BigEndian.AppendUint32(out, 0) // checksum, not verified
		out = binary.BigEndian.AppendUint32(out, uint32(offset+len(body)))
		out = binary.BigEndian.AppendUint32(out, uint32(len(table)))
		body = append(body, table...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	return append(out, body...)
}

func TestFinisherAddsObjects(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc, err := fromString(t, `<p>`).Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	opts := pdfgen.Options{UncompressedPDF: true, Finisher: func(d *pdfgen.Document, pdf *pdfwriter.PDF) error {
		calls++
		if d != doc {
			t.Error("the finisher receives another document")
		}
		note := pdf.Add(pdfwriter.NewDict("Type", pdfwriter.Name("Note"), "Text", pdfwriter.Text("finished")))
		pdf.Catalog().Set("Note", note)
		return nil
	}}
	var out bytes.Buffer
	if err := doc.WritePDF(&out, opts); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("the finisher was called %d times", calls)
	}
	parsePDF(t, out.Bytes())
	for _, want := range []string{"/Type /Note", "/Text (finished)", "/Note "} {
		if !bytes.Contains(out.Bytes(), []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
}

func TestFinisherErrorStopsWriting(t *testing.T) {
	h := fromString(t, `<p>`)
	errFinisher := errors.New("finisher failed")
	opts := pdfgen.Options{Finisher: func(*pdfgen.Document, *pdfwriter.PDF) error { return errFinisher }}

	var out bytes.Buffer
	if err := h.WritePDF(&out, opts); !errors.Is(err, errFinisher) {
		t.Errorf("WritePDF error = %v, want the error of the finisher", err)
	}
	if out.Len() != 0 {
		t.Errorf("WritePDF wrote %d bytes", out.Len())
	}

	path := filepath.Join(t.TempDir(), "out.pdf")
	if err := h.WriteFile(path, opts); !errors.Is(err, errFinisher) {
		t.Errorf("WriteFile error = %v, want the error of the finisher", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a failed WriteFile left %s behind", path)
	}
}
