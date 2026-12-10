package variants

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// fileWithAttachment returns a file with an embedded file of the given MIME
// type, announced in the EmbeddedFiles name tree, and the reference of its
// file specification.
func fileWithAttachment(mime string) (*writer.PDF, writer.Ref) {
	file := writer.New()
	stream := file.Add(&writer.Stream{
		Dict: writer.NewDict("Type", writer.Name("EmbeddedFile"), "Subtype", writer.Name(mime)),
		Data: []byte("data"),
	})
	spec := file.Add(writer.NewDict(
		"Type", writer.Name("Filespec"), "F", writer.Text("a"),
		"EF", writer.NewDict("F", stream),
	))
	file.Catalog().Set("Names", writer.NewDict("EmbeddedFiles", writer.NewDict("Names", writer.Array{writer.Text("a"), spec})))
	return file, spec
}

func specOf(t *testing.T, file *writer.PDF, ref writer.Ref) *writer.Dict {
	t.Helper()
	o, ok := file.Object(ref)
	if !ok {
		t.Fatalf("no object %v", ref)
	}
	return o.(*writer.Dict)
}

// xmpOf returns the metadata stream of file.
func xmpOf(t *testing.T, file *writer.PDF) (*writer.Stream, string) {
	t.Helper()
	ref, ok := file.Catalog().Get("Metadata")
	if !ok {
		t.Fatal("no /Metadata in the catalog")
	}
	o, _ := file.Object(ref.(writer.Ref))
	s := o.(*writer.Stream)
	return s, string(s.Data)
}

// infoText returns the text of the entry of the information dictionary.
func infoText(file *writer.PDF, key writer.Name) string {
	v, _ := file.Info().Get(key)
	s, _ := v.(writer.String)
	return string(s.Bytes())
}

func apply(t *testing.T, name string, file *writer.PDF, ctx Context) {
	t.Helper()
	v, ok := Lookup(name)
	if !ok {
		t.Fatalf("no variant %s", name)
	}
	v.Apply(file, ctx)
}

func TestPDFA1DropsEmbeddedFiles(t *testing.T) {
	file, spec := fileWithAttachment("application/pdf")
	apply(t, "pdf/a-1b", file, Context{Compress: true})
	names, _ := file.Catalog().Get("Names")
	if _, ok := names.(*writer.Dict).Get("EmbeddedFiles"); ok {
		t.Error("PDF/A-1 kept the EmbeddedFiles name tree")
	}
	if _, ok := specOf(t, file, spec).Get("EF"); ok {
		t.Error("PDF/A-1 kept the embedded file of a specification")
	}
	if _, ok := file.Catalog().Get("AF"); ok {
		t.Error("PDF/A-1 has associated files")
	}
	// ISO 19005-1 §6.7.2 forbids compressing the metadata.
	if s, _ := xmpOf(t, file); s.Compress == nil || *s.Compress {
		t.Errorf("PDF/A-1 metadata stream compress = %v, want false", s.Compress)
	}
}

func TestPDFA2KeepsOnlyPDFAttachments(t *testing.T) {
	for _, tc := range []struct {
		mime   string
		wantEF bool
	}{{"application/pdf", true}, {"text/plain", false}, {"", false}} {
		file, spec := fileWithAttachment(tc.mime)
		apply(t, "pdf/a-2b", file, Context{Compress: true})
		if _, ok := specOf(t, file, spec).Get("EF"); ok != tc.wantEF {
			t.Errorf("%q: embedded file kept = %v, want %v", tc.mime, ok, tc.wantEF)
		}
		if s, _ := xmpOf(t, file); s.Compress == nil || !*s.Compress {
			t.Errorf("PDF/A-2 metadata stream compress = %v, want true", s.Compress)
		}
	}
}

func TestPDFA2WithAFilespecWithoutAStreamDoesNotFail(t *testing.T) {
	file := writer.New()
	// An /EF that points nowhere, and one that is not a dictionary.
	file.Add(writer.NewDict("Type", writer.Name("Filespec"), "EF", writer.NewDict("F", writer.Ref{Num: 999})))
	file.Add(writer.NewDict("Type", writer.Name("Filespec"), "EF", writer.Int(1)))
	file.Add(writer.NewDict("Type", writer.Name("Filespec"), "EF", writer.NewDict("F", writer.Int(3))))
	apply(t, "pdf/a-2b", file, Context{})
	for n := 1; ; n++ {
		o, ok := file.Object(writer.Ref{Num: n})
		if !ok {
			break
		}
		if d, ok := o.(*writer.Dict); ok {
			if _, has := d.Get("EF"); has {
				t.Errorf("object %d kept an embedded file that is not a PDF stream", n)
			}
		}
	}
}

func TestPDFA3AssociatesFilesWithTheirRelationship(t *testing.T) {
	file, spec := fileWithAttachment("text/plain")
	other := file.Add(writer.NewDict("Type", writer.Name("Filespec"), "EF", writer.NewDict()))
	apply(t, "pdf/a-3b", file, Context{Attachments: []anchors.Attachment{
		{Spec: spec, Relationship: "Data"},
		{Spec: writer.Ref{}, Relationship: "Source"},
	}})
	if got, _ := specOf(t, file, spec).Get("AFRelationship"); got != writer.Name("Data") {
		t.Errorf("AFRelationship = %v, want Data", got)
	}
	if got, _ := specOf(t, file, other).Get("AFRelationship"); got != writer.Name("Unspecified") {
		t.Errorf("AFRelationship of an unlisted file = %v, want Unspecified", got)
	}
	af, _ := file.Catalog().Get("AF")
	if got := af.(writer.Array); len(got) != 2 || got[0] != spec || got[1] != other {
		t.Errorf("AF = %v, want %v and %v", got, spec, other)
	}
}

func TestPDFAAnnotationsArePrinted(t *testing.T) {
	file := writer.New()
	ref := file.Add(writer.NewDict("Type", writer.Name("Annot"), "F", writer.Int(2)))
	apply(t, "pdf/a-2b", file, Context{})
	o, _ := file.Object(ref)
	if got, _ := o.(*writer.Dict).Get("F"); got != writer.Int(annotationPrint) {
		t.Errorf("annotation flags = %v, want %d", got, annotationPrint)
	}
}

func TestPDFA4(t *testing.T) {
	m := &html.Metadata{}
	for _, tc := range []struct {
		variant     string
		conformance bool
		warn        bool
	}{{"pdf/a-4u", false, false}, {"pdf/a-4e", true, false}, {"pdf/a-4f", true, true}} {
		c := logging.StartCapture()
		file := writer.New()
		file.Info().Set("Producer", writer.Text("x"))
		apply(t, tc.variant, file, Context{Metadata: m})
		_, xmp := xmpOf(t, file)
		c.Close()

		if file.Info().Len() != 0 {
			t.Errorf("%s: the information dictionary has %v", tc.variant, file.Info().Keys())
		}
		if !strings.Contains(xmp, `<pdfaid:rev>2020</pdfaid:rev>`) || !strings.Contains(xmp, `pdfaid:part="4"`) {
			t.Errorf("%s: XMP has no PDF/A-4 identification:\n%s", tc.variant, xmp)
		}
		if got := strings.Contains(xmp, "pdfaid:conformance"); got != tc.conformance {
			t.Errorf("%s: XMP conformance = %v, want %v", tc.variant, got, tc.conformance)
		}
		if got := len(c.Lines()) == 1 && strings.Contains(c.Lines()[0], "requires embedded files"); got != tc.warn {
			t.Errorf("%s: logs = %q, want a warning: %v", tc.variant, c.Lines(), tc.warn)
		}
	}
}

func TestPDFA4fWithAnAttachmentHasNoWarning(t *testing.T) {
	c := logging.StartCapture()
	defer c.Close()
	file, spec := fileWithAttachment("text/plain")
	apply(t, "pdf/a-4f", file, Context{Attachments: []anchors.Attachment{{Spec: spec, Relationship: "Data"}}})
	if lines := c.Lines(); len(lines) != 0 {
		t.Errorf("logs = %q", lines)
	}
}

func TestPDFUAIdentification(t *testing.T) {
	for _, tc := range []struct {
		variant string
		want    []string
	}{
		{"pdf/ua-1", []string{`pdfuaid:part="1"`}},
		{"pdf/ua-2", []string{`pdfuaid:part="2"`, `pdfuaid:conformance="PDF/UA-2"`, `<pdfuaid:rev>2024</pdfuaid:rev>`}},
	} {
		file := writer.New()
		apply(t, tc.variant, file, Context{Compress: true})
		s, xmp := xmpOf(t, file)
		for _, want := range tc.want {
			if !strings.Contains(xmp, want) {
				t.Errorf("%s: XMP has no %q:\n%s", tc.variant, want, xmp)
			}
		}
		if s.Compress == nil || !*s.Compress {
			t.Errorf("%s: the metadata stream is not compressed", tc.variant)
		}
	}
}

func TestPDFXDatesAndIdentification(t *testing.T) {
	now := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	created := "2020-01-02"
	for _, tc := range []struct {
		variant string
		info    []writer.Name
		xmp     []string
		compres bool
	}{
		{"pdf/x-1a", []writer.Name{"GTS_PDFXVersion", "GTS_PDFXConformance"}, []string{`pdfxid:part="1"`, "PDF/X-1a:2003"}, true},
		{"pdf/x-3", []writer.Name{"GTS_PDFXVersion"}, []string{`pdfxid:part="3"`, "PDF/X-3:2003"}, true},
		{"pdf/x-4", nil, []string{"<pdfxid:GTS_PDFXVersion>PDF/X-4</pdfxid:GTS_PDFXVersion>", "xmpMM:DocumentID", "proof:pdf"}, false},
		{"pdf/x-5g", nil, []string{"PDF/X-5g"}, false},
	} {
		file := writer.New()
		apply(t, tc.variant, file, Context{
			Metadata: &html.Metadata{Created: &created}, Compress: true, Now: func() time.Time { return now },
		})
		for _, key := range tc.info {
			if _, ok := file.Info().Get(key); !ok {
				t.Errorf("%s: no %s in the information dictionary", tc.variant, key)
			}
		}
		if got, _ := file.Info().Get("Trapped"); got != writer.Name("False") {
			t.Errorf("%s: Trapped = %v", tc.variant, got)
		}
		// The creation date of the document is kept; the missing
		// modification date is now.
		if _, ok := file.Info().Get("CreationDate"); ok {
			t.Errorf("%s: the creation date of the document was replaced", tc.variant)
		}
		if got := infoText(file, "ModDate"); got != "D:20240506070809+00'00'" {
			t.Errorf("%s: ModDate = %q", tc.variant, got)
		}
		s, xmp := xmpOf(t, file)
		for _, want := range append(tc.xmp, "<xmp:CreateDate>2020-01-02</xmp:CreateDate>", "<xmp:ModifyDate>2024-05-06T07:08:09+00:00") {
			if !strings.Contains(xmp, want) {
				t.Errorf("%s: XMP has no %q:\n%s", tc.variant, want, xmp)
			}
		}
		if got := s.Compress != nil && *s.Compress; got != tc.compres {
			t.Errorf("%s: compressed = %v, want %v", tc.variant, got, tc.compres)
		}
	}
}

func TestPDFXWithoutMetadataDatesTheFileNow(t *testing.T) {
	file := writer.New()
	now := time.Date(2024, 5, 6, 7, 8, 9, 0, time.FixedZone("", -3*3600))
	apply(t, "pdf/x-4", file, Context{Now: func() time.Time { return now }})
	for _, key := range []writer.Name{"CreationDate", "ModDate"} {
		if got := infoText(file, key); got != "D:20240506070809-03'00'" {
			t.Errorf("%s = %q", key, got)
		}
	}
}

// The identifier of a PDF/X-4 document derives from its metadata, so that the
// same document gives the same file, and another gives another.
func TestPDFXDocumentIDIsDeterministic(t *testing.T) {
	now := func() time.Time { return time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC) }
	id := func(title string, xmp ...[]byte) string {
		file := writer.New()
		apply(t, "pdf/x-4", file, Context{Metadata: &html.Metadata{Title: &title}, XMP: xmp, Now: now})
		_, packet := xmpOf(t, file)
		_, after, _ := strings.Cut(packet, "<xmpMM:DocumentID>")
		got, _, _ := strings.Cut(after, "</xmpMM:DocumentID>")
		return got
	}
	a := id("a")
	if !strings.HasPrefix(a, "xmp.did:") || len(a) != len("xmp.did:")+36 {
		t.Fatalf("document ID = %q", a)
	}
	if got := id("a"); got != a {
		t.Errorf("the same document got %q and %q", a, got)
	}
	if got := id("b"); got == a {
		t.Error("another title gave the same document ID")
	}
	if got := id("a", []byte("<x/>")); got == a {
		t.Error("extra XMP gave the same document ID")
	}
}

func TestDebugAddsALinkOverEachAnchor(t *testing.T) {
	file := writer.New()
	page := file.AddPage(writer.NewDict("Type", writer.Name("Page")))
	other := file.AddPage(writer.NewDict("Type", writer.Name("Page")))
	apply(t, "debug", file, Context{Pages: []Page{
		{Ref: page, Matrix: matrix.Identity, Anchors: map[string][4]float64{"b": {1, 2, 3, 4}, "a": {5, 6, 7, 8}}},
		{Ref: other, Matrix: matrix.Identity},
		{Ref: writer.Ref{Num: 999}, Matrix: matrix.Identity, Anchors: map[string][4]float64{"x": {}}},
	}})
	o, _ := file.Object(page)
	annots, _ := o.(*writer.Dict).Get("Annots")
	var titles []string
	for _, ref := range annots.(writer.Array) {
		a, _ := file.Object(ref.(writer.Ref))
		title, _ := a.(*writer.Dict).Get("T")
		titles = append(titles, string(title.(writer.String).Bytes()))
	}
	if strings.Join(titles, ",") != "a,b" {
		t.Errorf("annotations named %v, want a and b in order", titles)
	}
	o, _ = file.Object(other)
	if _, ok := o.(*writer.Dict).Get("Annots"); ok {
		t.Error("a page without anchors got annotations")
	}
}

func TestOutputIntentSubtypeFollowsTheVariant(t *testing.T) {
	profile := &OutputProfile{Name: "profile (1)", Profile: writer.Ref{Num: 7}}
	for variant, want := range map[string]string{
		"pdf/a-2b": "GTS_PDFA1", "pdf/a-4f": "GTS_PDFA1", "pdf/x-4": "GTS_PDFX", "": "GTS_PDFX", "pdf/ua-1": "GTS_PDFX",
	} {
		catalog := writer.NewDict()
		SetOutputIntent(catalog, variant, profile)
		intents, _ := catalog.Get("OutputIntents")
		intent := intents.(writer.Array)[0].(*writer.Dict)
		if got, _ := intent.Get("S"); got != writer.Name(want) {
			t.Errorf("%q: subtype %v, want %s", variant, got, want)
		}
		if got, _ := intent.Get("DestOutputProfile"); got != profile.Profile {
			t.Errorf("%q: profile %v", variant, got)
		}
	}
	catalog := writer.NewDict()
	SetOutputIntent(catalog, "pdf/a-2b", nil)
	if _, ok := catalog.Get("OutputIntents"); ok {
		t.Error("a nil profile set an output intent")
	}
}

func TestContextNowDefaultsToTheClock(t *testing.T) {
	before := time.Now()
	if got := (Context{}).now(); got.Before(before) || time.Since(got) > time.Minute {
		t.Errorf("now() = %v", got)
	}
}

func TestEveryVariantAppliesToAnEmptyFile(t *testing.T) {
	for _, name := range Names() {
		var out bytes.Buffer
		file := writer.New()
		apply(t, name, file, Context{Compress: true})
		if err := file.Write(&out, writer.WriteOptions{Identifier: []byte("id")}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
