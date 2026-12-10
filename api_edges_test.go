package pdfgen_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestCSSFromReaderReportsReadErrors(t *testing.T) {
	if _, err := pdfgen.CSSFromReader(failingReader{}); err == nil {
		t.Error("a failing reader gave no error")
	}
}

func TestDiskCacheNeedsAFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err := pdfgen.NewDiskCache(file); err == nil {
		c.Close()
		t.Error("a file was taken as the folder of a disk cache")
	}
	if c, err := pdfgen.NewDiskCache(filepath.Join(file, "sub")); err == nil {
		c.Close()
		t.Error("a folder below a file was created")
	}
}

func TestDiskCacheFolderIsPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	c, err := pdfgen.NewDiskCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries %v, error %v", entries, err)
	}
	for _, p := range []string{dir, filepath.Join(dir, entries[0].Name())} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm&0o077 != 0 && filepath.Separator == '/' {
			t.Errorf("%s has permissions %v: others can read the cache", p, perm)
		}
	}
}

func TestAttachmentFromFileDatesAndErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("attached"), 0o600); err != nil {
		t.Fatal(err)
	}
	mod := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
	a, err := pdfgen.AttachmentFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Modified.Equal(mod) {
		t.Errorf("modified %v, want %v", a.Modified, mod)
	}
	if a.Created.IsZero() || a.Created.After(time.Now().Add(time.Minute)) {
		t.Errorf("created %v", a.Created)
	}
	if _, err := pdfgen.AttachmentFromFile(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing file gave no error")
	}
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := h.WritePDF(&out, pdfgen.Options{Attachments: []*pdfgen.Attachment{a}, UncompressedPDF: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "a.txt") || !strings.Contains(out.String(), "D:20200102030405Z") {
		t.Error("the attachment is not embedded with its name and date")
	}
}

func TestWriteFileFailures(t *testing.T) {
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := doc.WriteFile(filepath.Join(dir, "missing", "x.pdf"), pdfgen.Options{}); err == nil {
		t.Error("a missing folder gave no error")
	}
	if err := doc.WriteFile(filepath.Join(dir, "x.pdf"), pdfgen.Options{Zoom: -1}); err == nil {
		t.Error("an invalid zoom gave no error")
	}
	if _, err := os.Stat(filepath.Join(dir, "x.pdf")); !os.IsNotExist(err) {
		t.Errorf("a file was left by invalid options: %v", err)
	}
	failing := pdfgen.Options{Finisher: func(*pdfgen.Document, *pdfwriter.PDF) error { return errors.New("boom") }}
	if err := doc.WriteFile(filepath.Join(dir, "y.pdf"), failing); err == nil {
		t.Error("a failing finisher gave no error")
	}
	if _, err := os.Stat(filepath.Join(dir, "y.pdf")); !os.IsNotExist(err) {
		t.Errorf("a partial file was left: %v", err)
	}
	if err := h.WriteFile(filepath.Join(dir, "z.pdf"), pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := h.WriteFile(filepath.Join(dir, "w.pdf"), pdfgen.Options{Zoom: -1}); err == nil {
		t.Error("HTML.WriteFile accepted an invalid zoom")
	}
}

func TestFontCacheDirOption(t *testing.T) {
	fonts := pdfgen.NewFontConfiguration(pdfgen.WithFontCacheDir(t.TempDir()), pdfgen.WithoutSystemFonts())
	h, err := pdfgen.HTMLFromString(`<p>x`)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.WritePDF(io.Discard, pdfgen.Options{FontConfig: fonts}); err != nil {
		t.Fatal(err)
	}
}
