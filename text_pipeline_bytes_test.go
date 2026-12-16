package pdfgen_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// These digests were recorded using only the bundled fonts: the HarfBuzz one
// from 8edc20f, the other after unhinted subsets cleared their maxp hinting
// limits, both again once the word after a line alone decided whether it
// is hyphenated at its soft hyphens. HarfBuzz font subsetting can change
// the PDF bytes in a cgo build even when shaping uses GoText.
func TestTextPipelinePDFGolden(t *testing.T) {
	const fixture = "testdata/text-pipeline/edges.html"
	const origin = "https://fixtures.invalid/"
	root := testutil.ModuleRoot(t)
	files, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := files.Close(); err != nil {
			t.Error(err)
		}
	})
	// Font resource URLs contribute to the PDF's font names.
	fetcher := fetcherFunc(func(_ context.Context, url string, _ http.Header) (*pdfgen.Response, error) {
		name, ok := strings.CutPrefix(url, origin)
		if !ok {
			return nil, &pdfgen.FatalError{URL: url, Err: fmt.Errorf("unexpected fixture origin")}
		}
		body, err := files.Open(filepath.FromSlash(name))
		if err != nil {
			return nil, &pdfgen.FatalError{URL: url, Err: err}
		}
		return &pdfgen.Response{URL: url, Status: http.StatusOK, Body: body}, nil
	})
	for _, shaper := range []pdfgen.Shaper{pdfgen.ShaperGoText, pdfgen.ShaperHarfBuzz} {
		want := "8d407603583c2be8feae5164dda4b4750ec67734b9c8eb82950be935c9b2d4de"
		if harfbuzz.Available() {
			want = "87e07c9b83f3676fe80d0c3e88e48ed466dbd1b1d3d5970262dd6f455dccafb8"
		} else if shaper == pdfgen.ShaperHarfBuzz {
			continue
		}
		t.Run(string(shaper), func(t *testing.T) {
			fonts := pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts())
			got := renderTextPipelinePDF(t, filepath.Join(root, filepath.FromSlash(fixture)),
				pdfgen.Options{Shaper: shaper, FontConfig: fonts}, pdfgen.WithBaseURL(origin+fixture), pdfgen.WithFetcher(fetcher))
			if digest := fmt.Sprintf("%x", sha256.Sum256(got)); digest != want {
				t.Errorf("PDF SHA-256 = %s, want %s", digest, want)
			}
		})
	}
}

// Set PDFGEN_BASE_BINARY to a pdfgen CLI built from the revision to compare.
func TestTextPipelinePDFBytes(t *testing.T) {
	base := os.Getenv("PDFGEN_BASE_BINARY")
	if base == "" {
		t.Skip("set PDFGEN_BASE_BINARY for a revision-to-revision PDF comparison")
	}
	root := testutil.ModuleRoot(t)
	fixtures := []string{
		"bench/text.html", "bench/table.html", "bench/layout.html", "bench/pages.html",
		"bench/svg.html", "resources/doc1.html", "verapdf/vertical.html", "text-pipeline/edges.html",
	}
	for _, shaper := range []pdfgen.Shaper{pdfgen.ShaperGoText, pdfgen.ShaperHarfBuzz} {
		if shaper == pdfgen.ShaperHarfBuzz && !harfbuzz.Available() {
			continue
		}
		for _, name := range fixtures {
			t.Run(string(shaper)+"/"+name, func(t *testing.T) {
				input := filepath.Join(root, "testdata", name)
				expected := filepath.Join(t.TempDir(), "base.pdf")
				cmd := exec.CommandContext(t.Context(), base, "--shaper", string(shaper), "-q", input, expected)
				if log, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("baseline render: %v\n%s", err, log)
				}
				want, err := os.ReadFile(expected)
				if err != nil {
					t.Fatal(err)
				}
				got := renderTextPipelinePDF(t, input, pdfgen.Options{Shaper: shaper})
				if !bytes.Equal(got, want) {
					t.Errorf("PDF differs at byte %d (current: %d bytes, baseline: %d bytes)", commonPrefixBytes(got, want), len(got), len(want))
				}
			})
		}
	}
}

func renderTextPipelinePDF(t *testing.T, input string, opts pdfgen.Options, source ...pdfgen.SourceOption) []byte {
	t.Helper()
	html, err := pdfgen.HTMLFromFile(input, source...)
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := html.WritePDF(&got, opts); err != nil {
		t.Fatal(err)
	}
	return got.Bytes()
}

func commonPrefixBytes(a, b []byte) int {
	n := min(len(a), len(b))
	for i := range n {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}
