//go:build verapdf

package pdfgen_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// The tests of this file validate the PDF/A and PDF/UA variants of the
// documents in testdata/verapdf and testdata/samples with veraPDF. Run them
// with:
//
//	go test -tags verapdf -run TestVeraPDF .
//
// The VERAPDF environment variable names the veraPDF command; it defaults to
// verapdf. The files that fail are kept in testdata/results/verapdf.

// veraPDFFlavours maps each variant to its veraPDF validation profile.
var veraPDFFlavours = []struct{ variant, flavour string }{
	{"pdf/a-1b", "1b"},
	{"pdf/a-2b", "2b"},
	{"pdf/a-3b", "3b"},
	{"pdf/a-2u", "2u"},
	{"pdf/a-3u", "3u"},
	{"pdf/a-4u", "4"},
	{"pdf/a-1a", "1a"},
	{"pdf/a-2a", "2a"},
	{"pdf/a-3a", "3a"},
	{"pdf/a-4e", "4e"},
	{"pdf/a-4f", "4f"},
	{"pdf/ua-1", "ua1"},
	{"pdf/ua-2", "ua2"},
}

const (
	interpolatedImages = "images are interpolated unless image-rendering says otherwise"
	unmappedTableParts = "THead, TBody and TFoot are not standard structure types in PDF 1.4 and have no role map"
	noAttachment       = "PDF/A-4f requires embedded files, and the document has none"
)

// knownFailures lists, by document and veraPDF flavour, the rules that the
// files are known to break, as "clause-test", with the reason. A rule listed
// here that the file does not break is reported too, to keep the list exact.
var knownFailures = map[string]map[string]map[string]string{
	"testdata/verapdf/document.html": {
		"1a": {"6.2.4-3": interpolatedImages, "6.8.3.4-1": unmappedTableParts},
		"1b": {"6.2.4-3": interpolatedImages},
		"2a": {"6.2.8-3": interpolatedImages},
		"2b": {"6.2.8-3": interpolatedImages},
		"2u": {"6.2.8-3": interpolatedImages},
		"3a": {"6.2.8-3": interpolatedImages},
		"3b": {"6.2.8-3": interpolatedImages},
		"3u": {"6.2.8-3": interpolatedImages},
		"4": {
			"6.2.7.1-3": interpolatedImages,
			"6.7.3-3":   "the identification of PDF/A-4u has the conformance U, which PDF/A-4 does not define",
		},
		"4e": {"6.2.7.1-3": interpolatedImages},
		"4f": {"6.2.7.1-3": interpolatedImages, "6.9-5": noAttachment},
		"ua2": {
			"8.2.5.25-1":               "lists with labels have no ListNumbering attribute",
			"Table 5. Document-Span-1": "the text of anonymous blocks is a Span child of the Document",
			"8.8-1":                    "internal links point to named destinations, not to structure destinations",
		},
	},
}

// veraPDFReport is the machine-readable report of veraPDF.
type veraPDFReport struct {
	Jobs []struct {
		Name   string `xml:"item>name"`
		Report *struct {
			Compliant bool `xml:"isCompliant,attr"`
			Rules     []struct {
				Clause      string `xml:"clause,attr"`
				Test        string `xml:"testNumber,attr"`
				Status      string `xml:"status,attr"`
				Description string `xml:"description"`
			} `xml:"details>rule"`
		} `xml:"validationReport"`
	} `xml:"jobs>job"`
}

// veraPDFDocuments returns the HTML documents to validate.
func veraPDFDocuments(t *testing.T) []string {
	var docs []string
	for _, pattern := range []string{"testdata/verapdf/*.html", "testdata/samples/*.html", "testdata/samples/*/*.html"} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, matches...)
	}
	if len(docs) == 0 {
		t.Fatal("no document to validate")
	}
	return docs
}

func TestVeraPDF(t *testing.T) {
	command := os.Getenv("VERAPDF")
	if command == "" {
		command = "verapdf"
	}
	if _, err := exec.LookPath(command); err != nil {
		t.Fatalf("veraPDF not found: %v", err)
	}
	docs := veraPDFDocuments(t)
	sources := make([]*pdfgen.Document, len(docs))
	for i, path := range docs {
		h, err := pdfgen.HTMLFromFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if sources[i], err = h.Render(pdfgen.Options{}); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}

	for _, f := range veraPDFFlavours {
		t.Run(f.variant, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			// files maps the names of the files to their documents: veraPDF
			// may report the paths it is given in another form, such as with
			// symbolic links resolved.
			files := map[string]string{}
			var args []string
			for i, doc := range sources {
				var out bytes.Buffer
				if err := doc.WritePDF(&out, pdfgen.Options{PDFVariant: f.variant}); err != nil {
					t.Fatalf("%s: %v", docs[i], err)
				}
				// Documents of different folders may share their name.
				name := fmt.Sprintf("%03d-%s.pdf", i, strings.TrimSuffix(filepath.Base(docs[i]), ".html"))
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				files[name] = docs[i]
				args = append(args, path)
			}

			cmd := exec.Command(command, append([]string{"--flavour", f.flavour, "--format", "mrr"}, args...)...)
			output, err := cmd.Output()
			var exitErr *exec.ExitError
			// veraPDF exits with 1 when a file is not compliant.
			if err != nil && !(errors.As(err, &exitErr) && exitErr.ExitCode() == 1) {
				t.Fatalf("veraPDF: %v", err)
			}
			var report veraPDFReport
			if err := xml.Unmarshal(output, &report); err != nil {
				t.Fatalf("veraPDF report: %v", err)
			}
			if len(report.Jobs) != len(args) {
				t.Fatalf("veraPDF validated %d files, want %d", len(report.Jobs), len(args))
			}

			for _, job := range report.Jobs {
				name := filepath.Base(job.Name)
				doc, ok := files[name]
				if !ok {
					t.Errorf("veraPDF reported an unknown file %s", job.Name)
					continue
				}
				if job.Report == nil {
					t.Errorf("%s: veraPDF could not validate the file", doc)
					continue
				}
				known := knownFailures[filepath.ToSlash(doc)][f.flavour]
				broken := map[string]bool{}
				var unexpected []string
				for _, rule := range job.Report.Rules {
					id := rule.Clause + "-" + rule.Test
					if rule.Status != "failed" {
						continue
					}
					broken[id] = true
					if _, ok := known[id]; !ok {
						unexpected = append(unexpected, id+": "+rule.Description)
					}
				}
				if len(unexpected) > 0 {
					sort.Strings(unexpected)
					t.Errorf("%s breaks %s:\n%s", doc, f.variant, strings.Join(slices.Compact(unexpected), "\n"))
					keepFailedFile(t, filepath.Join(dir, name), f.flavour)
				}
				for id := range known {
					if !broken[id] {
						t.Errorf("%s no longer breaks rule %s of %s: remove it from the known failures", doc, id, f.variant)
					}
				}
			}
		})
	}
}

// keepFailedFile copies path to testdata/results/verapdf.
func keepFailedFile(t *testing.T, path, flavour string) {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Logf("cannot keep the file: %v", err)
		return
	}
	dir := filepath.Join("testdata", "results", "verapdf")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Logf("cannot keep the file: %v", err)
		return
	}
	kept := filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), ".pdf")+"-"+flavour+".pdf")
	if err := os.WriteFile(kept, data, 0o644); err != nil {
		t.Logf("cannot keep the file: %v", err)
		return
	}
	t.Logf("kept %s", kept)
}
