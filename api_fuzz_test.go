package pdfgen_test

import (
	"bytes"
	"context"
	"html"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// servesFetcher answers every URL with the same bytes.
type servesFetcher struct {
	data []byte
	mime string
}

func (f servesFetcher) Fetch(_ context.Context, url string, _ http.Header) (*urls.Response, error) {
	return &urls.Response{
		Body:     io.NopCloser(bytes.NewReader(f.data)),
		URL:      url,
		MIMEType: f.mime,
	}, nil
}

func translucentPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for i := range 6 {
		img.Set(i%3, i/3, color.NRGBA{R: uint8(40 * i), G: 90, B: 200, A: 128})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// FuzzDiskCacheURL loads an image from any URL through a disk cache: the
// cache keeps its files inside its folder whatever the URL, and the PDF file
// is the one that a memory cache gives.
func FuzzDiskCacheURL(f *testing.F) {
	for _, seed := range []string{
		"a.png", "../../etc/passwd", "/abs/path.png", `..\..\evil.png`, "http://h/a/../../b.png?q=1#f",
		"file:///tmp/x.png", "data:image/png;base64,AAAA", "a\x00b.png", "%2e%2e%2f%2e%2e%2fx.png",
		strings.Repeat("long/", 2000) + "x.png", "ünï/çödé.png", "C:\\Windows\\x.png", "con", "nul.png",
		"x.png?" + strings.Repeat("a", 5000), "\n/../x", "~/x.png", ".", "..", "",
	} {
		f.Add(seed)
	}
	data := translucentPNG()
	f.Fuzz(func(t *testing.T, url string) {
		fetcher := servesFetcher{data: data, mime: "image/png"}
		page := `<img src="` + html.EscapeString(url) + `">`
		h, err := pdfgen.HTMLFromString(page, pdfgen.WithBaseURL("http://example.test/dir/"), pdfgen.WithFetcher(fetcher))
		if err != nil {
			return
		}
		root := t.TempDir()
		cacheDir := filepath.Join(root, "cache")
		cache, err := pdfgen.NewDiskCache(cacheDir)
		if err != nil {
			t.Fatal(err)
		}
		opts := pdfgen.Options{UncompressedPDF: true, PDFIdentifier: []byte("id")}
		var want, got bytes.Buffer
		if err := h.WritePDF(&want, opts); err != nil {
			return
		}
		opts.Cache = cache
		if err := h.WritePDF(&got, opts); err != nil {
			t.Fatalf("a disk cache failed where a memory cache did not: %v", err)
		}
		if !bytes.Equal(got.Bytes(), want.Bytes()) {
			t.Error("the file written with a disk cache differs from the one with a memory cache")
		}
		// Nothing is written outside the folder of the cache.
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "cache" {
			t.Fatalf("files outside the cache folder: %v", entries)
		}
		if err := filepath.WalkDir(cacheDir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !strings.HasPrefix(path, cacheDir+string(filepath.Separator)) && path != cacheDir {
				t.Errorf("%s is outside %s", path, cacheDir)
			}
			if !d.IsDir() && d.Type() != 0 {
				t.Errorf("%s is not a regular file", path)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := cache.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(cacheDir); !os.IsNotExist(err) {
			t.Errorf("the cache folder is left after Close: %v", err)
		}
	})
}

// FuzzAttachmentNames embeds files whose name, description, relationship and
// URL are arbitrary: the file keeps the structure it has with plain values,
// so that none of them can add objects or entries to the PDF file.
func FuzzAttachmentNames(f *testing.F) {
	for _, seed := range []struct{ name, desc, rel, path string }{
		{"a.txt", "d", "Data", "x.txt"},
		{"", "", "", ""},
		{"../../etc/passwd", "", "Source", "../../etc/passwd"},
		{`a) >> /Type /Catalog (`, "x\ny", "A /B", "a%29b"},
		{"\x00\xff\xfe", "\\", "Unspecified", "a%00b"},
		{"endobj\n99 0 obj\n<< /Type /Filespec >>\nendobj", ")\n>>\nendobj\n", "/X >> /Y", "%0a%0d/x"},
		{strings.Repeat("n", 70000), strings.Repeat("(", 3000), strings.Repeat("R", 300), strings.Repeat("p/", 3000)},
		{"é日本語😀", "é", "é", "日本"},
		{"CON", "", "", "?#"},
	} {
		f.Add(seed.name, seed.desc, seed.rel, seed.path, uint8(0))
	}
	f.Add("a.txt", "d", "Data", "x.txt", uint8(1))
	f.Add("a.txt", "d", "Data", "x.txt", uint8(2))
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		f.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		f.Fatal(err)
	}
	fetcher := servesFetcher{data: []byte("attached"), mime: "text/plain"}
	api.DisableConfigDir()
	// objects parses a PDF file and returns the number of its objects. Any
	// name is a relationship that is written as it is (ISO 32000-2 Annex E
	// allows names of other registries), so files are only validated when the
	// relationship is one of those of Table 43.
	objects := func(t *testing.T, out []byte, validate bool) int {
		conf := model.NewDefaultConfiguration()
		conf.ValidationMode = model.ValidationRelaxed
		read := api.ReadContext
		if validate {
			read = api.ReadValidateAndOptimize
		}
		ctx, err := read(bytes.NewReader(out), conf)
		if err != nil {
			t.Fatalf("PDF parser rejects the output: %v", err)
		}
		return len(ctx.Table)
	}
	known := map[string]bool{"": true, "Source": true, "Data": true, "Alternative": true, "Supplement": true,
		"EncryptedPayload": true, "FormData": true, "Schema": true, "Unspecified": true}
	f.Fuzz(func(t *testing.T, name, desc, rel, path string, mode uint8) {
		attach := func(name, desc, rel, path string) *pdfgen.Attachment {
			var a *pdfgen.Attachment
			if mode&1 != 0 {
				a = pdfgen.AttachmentFromURL("http://example.test/"+path, pdfgen.WithFetcher(fetcher))
			} else {
				a = pdfgen.AttachmentFromString("attached")
			}
			a.Name, a.Description, a.Relationship = name, desc, rel
			return a
		}
		opts := pdfgen.Options{UncompressedPDF: true, PDFIdentifier: []byte("id")}
		if mode&2 != 0 {
			opts.PDFVariant = "pdf/a-3b"
		}
		var base, out bytes.Buffer
		opts.Attachments = []*pdfgen.Attachment{attach("a.txt", "d", "Data", "x.txt")}
		if err := doc.WritePDF(&base, opts); err != nil {
			t.Fatal(err)
		}
		opts.Attachments = []*pdfgen.Attachment{attach(name, desc, rel, path)}
		if err := doc.WritePDF(&out, opts); err != nil {
			return
		}
		if got, want := objects(t, out.Bytes(), known[rel]), objects(t, base.Bytes(), true); got != want {
			t.Errorf("the file has %d objects with the attachment, %d with plain values", got, want)
		}
	})
}
