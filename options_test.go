package pdfgen_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

// optionFields maps each rendering option of the library, by the name it
// has in the documentation of the command line and of the options, to its
// field in Options. The arguments that are not options in the other APIs
// (zoom, finisher, font_config and counter_style) are fields too.
var optionFields = map[string]string{
	"stylesheets":              "Stylesheets",
	"attachments":              "Attachments",
	"attachment_relationships": "AttachmentRelationships",
	"pdf_identifier":           "PDFIdentifier",
	"pdf_variant":              "PDFVariant",
	"pdf_version":              "PDFVersion",
	"pdf_forms":                "PDFForms",
	"pdf_tags":                 "PDFTags",
	"uncompressed_pdf":         "UncompressedPDF",
	"xmp_metadata":             "XMPMetadata",
	"custom_metadata":          "CustomMetadata",
	"presentational_hints":     "PresentationalHints",
	"output_intent":            "OutputIntent",
	"optimize_images":          "OptimizeImages",
	"jpeg_quality":             "JPEGQuality",
	"dpi":                      "DPI",
	"full_fonts":               "FullFonts",
	"hinting":                  "Hinting",
	"cache":                    "Cache",

	"zoom":          "Zoom",
	"finisher":      "Finisher",
	"font_config":   "FontConfig",
	"counter_style": "CounterStyle",
}

func TestOptionsCoverEveryDefaultOption(t *testing.T) {
	if got := len(optionFields); got != 23 {
		t.Errorf("%d options mapped, want the 19 default options and 4 arguments", got)
	}
	typ := reflect.TypeOf(pdfgen.Options{})
	mapped := map[string]bool{}
	for option, field := range optionFields {
		if _, ok := typ.FieldByName(field); !ok {
			t.Errorf("option %s has no field %s", option, field)
		}
		mapped[field] = true
	}
	var unmapped []string
	for i := 0; i < typ.NumField(); i++ {
		if f := typ.Field(i); f.IsExported() && !mapped[f.Name] {
			unmapped = append(unmapped, f.Name)
		}
	}
	sort.Strings(unmapped)
	if len(unmapped) > 0 {
		t.Errorf("fields without an option: %s", strings.Join(unmapped, ", "))
	}
}

func TestOptionsOfLaterMilestonesAreRejected(t *testing.T) {
	h := fromString(t, `<p>`)
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		field string
		opts  pdfgen.Options
		// render tells whether rendering uses the option, besides writing.
		render bool
	}{
		{"PDFVariant", pdfgen.Options{PDFVariant: "pdf/a-3b"}, true},
		{"PDFForms", pdfgen.Options{PDFForms: true}, true},
		{"PDFTags", pdfgen.Options{PDFTags: true}, false},
		{"OutputIntent", pdfgen.Options{OutputIntent: "srgb"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			want := tt.field + " is not supported yet"
			_, err := h.Render(tt.opts)
			switch {
			case tt.render && (err == nil || !strings.Contains(err.Error(), want)):
				t.Errorf("Render error = %v, want %q", err, want)
			case !tt.render && err != nil:
				t.Errorf("Render error = %v, want none", err)
			}
			var out bytes.Buffer
			if err := doc.WritePDF(&out, tt.opts); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("WritePDF error = %v, want %q", err, want)
			}
			if out.Len() != 0 {
				t.Errorf("WritePDF wrote %d bytes before failing", out.Len())
			}
		})
	}
}

func TestJPEGQualityIsClamped(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := fromString(t, `<img src="not-optimized.jpg">`, pdfgen.WithBaseURL(testutil.ResourceURL(t, "x")))
	write := func(quality int) []byte {
		t.Helper()
		return render(t, h, pdfgen.Options{UncompressedPDF: true, JPEGQuality: quality})
	}
	worst, best := write(1), write(100)
	if bytes.Equal(worst, best) {
		t.Fatal("qualities 1 and 100 give the same file")
	}
	if !bytes.Equal(write(-5), worst) {
		t.Error("quality -5 differs from quality 1")
	}
	if !bytes.Equal(write(150), best) {
		t.Error("quality 150 differs from quality 100")
	}
	if bytes.Equal(write(0), worst) {
		t.Error("quality 0, which keeps the image, gives the file of quality 1")
	}
	for quality, want := range map[int]int{-5: 1, 0: 0, 1: 1, 50: 50, 100: 100, 150: 100} {
		if got := pdfgen.JPEGQualityOf(pdfgen.Options{JPEGQuality: quality}); got != want {
			t.Errorf("quality %d is used as %d, want %d", quality, got, want)
		}
	}
}

// countingFetcher counts the requests for each URL made to the default
// fetcher.
type countingFetcher struct {
	mu       sync.Mutex
	requests map[string]int
}

func (f *countingFetcher) Fetch(ctx context.Context, url string, header http.Header) (*pdfgen.Response, error) {
	f.mu.Lock()
	f.requests[url]++
	f.mu.Unlock()
	return pdfgen.NewDefaultFetcher().Fetch(ctx, url, header)
}

func TestCacheIsSharedBetweenRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	image := testutil.ResourceURL(t, "pattern.png")
	for _, tt := range []struct {
		name   string
		shared bool
		want   int
	}{
		{"shared cache", true, 1},
		{"cache of each rendering", false, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fetcher := &countingFetcher{requests: map[string]int{}}
			h := fromString(t, `<img src="pattern.png">`, pdfgen.WithBaseURL(image), pdfgen.WithFetcher(fetcher))
			var cache *pdfgen.Cache
			if tt.shared {
				cache = pdfgen.NewCache()
			}
			for i := 0; i < 2; i++ {
				if _, err := h.Render(pdfgen.Options{Cache: cache}); err != nil {
					t.Fatal(err)
				}
			}
			if got := fetcher.requests[image]; got != tt.want {
				t.Errorf("the image was fetched %d times, want %d", got, tt.want)
			}
		})
	}
}

func TestCounterStyleIsSharedBetweenRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	const list = `<style>@page { size: 100px; margin: 0 }</style><ol style="list-style-type: stars"><li>a</ol>`
	const definition = `<style>@counter-style stars { system: cyclic; symbols: "*"; suffix: " " }</style>`
	defining := fakeHTML(t, definition+list)
	using := fakeHTML(t, list)
	opts := pdfgen.Options{PDFIdentifier: []byte("id")}

	defined := writeFakePDF(t, defining, opts)
	if bytes.Equal(writeFakePDF(t, using, opts), defined) {
		t.Fatal("the list renders the same with and without the counter style")
	}

	opts.CounterStyle = pdfgen.NewCounterStyle()
	writeFakePDF(t, defining, opts)
	if !bytes.Equal(writeFakePDF(t, using, opts), defined) {
		t.Error("the counter style defined by the first rendering is not used by the second")
	}
}

func TestCounterStylePredefinedAgainForEachRender(t *testing.T) {
	testutil.AssertNoLogs(t)
	const list = `<style>@page { size: 100px; margin: 0 }</style><ol style="list-style-type: lower-roman"><li>a</ol>`
	const redefinition = `<style>@counter-style lower-roman { system: cyclic; symbols: "*"; suffix: " " }</style>`
	opts := pdfgen.Options{PDFIdentifier: []byte("id")}
	predefined := writeFakePDF(t, fakeHTML(t, list), opts)

	opts.CounterStyle = pdfgen.NewCounterStyle()
	if bytes.Equal(writeFakePDF(t, fakeHTML(t, redefinition+list), opts), predefined) {
		t.Fatal("the document does not redefine lower-roman")
	}
	if !bytes.Equal(writeFakePDF(t, fakeHTML(t, list), opts), predefined) {
		t.Error("a predefined counter style redefined by a rendering stays redefined for the next one")
	}
}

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

// hintedFont returns a TrueType font with a font program (fpgm table) and
// a glyph for "A", made from a test font without its color tables.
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

// failingWriter fails every write with err.
type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteErrorIsWrapped(t *testing.T) {
	doc, err := fromString(t, `<p>`).Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	errDisk := errors.New("disk full")
	err = doc.WritePDF(failingWriter{errDisk}, pdfgen.Options{})
	if !errors.Is(err, errDisk) {
		t.Fatalf("WritePDF error = %v, want the error of the writer", err)
	}
	if n := strings.Count(err.Error(), "write PDF"); n != 1 {
		t.Errorf("WritePDF error %q says %q %d times", err, "write PDF", n)
	}
}

func TestAttachmentSources(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(path, []byte("first content"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("served " + r.URL.Path))
	}))
	defer server.Close()

	before := time.Now()
	fromFile, err := pdfgen.AttachmentFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		attachment *pdfgen.Attachment
		content    string
		baseURL    string
		fileDates  bool
	}{
		{"file", fromFile, "second content", fileURL(path), true},
		{"URL", pdfgen.AttachmentFromURL(server.URL + "/a.txt"), "served /a.txt", server.URL + "/a.txt", false},
		{"guessed path", pdfgen.AttachmentGuess(path), "second content", fileURL(path), false},
		{"guessed URL", pdfgen.AttachmentGuess(server.URL + "/b.txt"), "served /b.txt", server.URL + "/b.txt", false},
		{"reader", pdfgen.AttachmentFromReader(strings.NewReader("read content")), "read content", "", false},
		{"string", pdfgen.AttachmentFromString("string content"), "string content", "", false},
		{"bytes", pdfgen.AttachmentFromBytes([]byte("byte content")), "byte content", "", false},
		{"base URL", pdfgen.AttachmentFromString("based", pdfgen.WithBaseURL("https://example.test/a/")),
			"based", "https://example.test/a/", false},
	}
	after := time.Now()
	// The sources are read when the attachments are, not when they are made.
	if err := os.WriteFile(path, []byte("second content"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := tt.attachment
			content, baseURL, err := pdfgen.ReadAttachment(a)
			if err != nil {
				t.Fatal(err)
			}
			if string(content) != tt.content || baseURL != tt.baseURL {
				t.Errorf("read %q with base URL %q, want %q with %q", content, baseURL, tt.content, tt.baseURL)
			}
			if a.Name != "" || a.Description != "" || a.Relationship != "" {
				t.Errorf("name %q, description %q, relationship %q, want none", a.Name, a.Description, a.Relationship)
			}
			if tt.fileDates {
				if a.Created.IsZero() || a.Created.After(after) {
					t.Errorf("created %v, want the change time of the file, before %v", a.Created, after)
				}
				if !a.Modified.Equal(first.ModTime()) {
					t.Errorf("modified %v, want the first modification time of the file", a.Modified)
				}
				return
			}
			for _, date := range []time.Time{a.Created, a.Modified} {
				if date.Before(before) || date.After(after) {
					t.Errorf("date %v, want the time the attachment was made, between %v and %v", date, before, after)
				}
			}
		})
	}

	if _, err := pdfgen.AttachmentFromFile(filepath.Join(dir, "missing.txt")); err == nil {
		t.Error("an attachment from a missing file was made")
	}
}

func TestAttachmentsOptionEmbedsFiles(t *testing.T) {
	h := fromString(t, `<p>`)
	var out bytes.Buffer
	err := h.WritePDF(&out, pdfgen.Options{
		UncompressedPDF: true,
		Attachments: []*pdfgen.Attachment{
			pdfgen.AttachmentFromString("first file"),
			pdfgen.AttachmentFromString("second file"),
		},
		AttachmentRelationships: []string{"Data"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out.String(), "/Type /Filespec"); n != 2 {
		t.Errorf("%d embedded files, want 2", n)
	}
}

func TestNilAttachmentIsRejected(t *testing.T) {
	h := fromString(t, `<p>`)
	err := h.WritePDF(io.Discard, pdfgen.Options{Attachments: []*pdfgen.Attachment{nil}})
	if err == nil || !strings.Contains(err.Error(), "nil attachment") {
		t.Errorf("error = %v, want one about the nil attachment", err)
	}
}
