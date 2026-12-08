package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A conversion that fails while the PDF is written must not destroy the file
// the person already had at the output path.
func TestFailedWriteKeepsThePreviousOutput(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := writeFile(t, dir, "keep.pdf", "PRECIOUS")

	// The XMP file is read while the PDF is written, after the rendering.
	code, stdout, stderr := inProcess(t, "", "--xmp-metadata", filepath.Join(dir, "missing.xmp"), in, out)
	if code != 1 || len(stdout) != 0 || !bytes.Contains(stderr, []byte("missing.xmp")) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := readPDF(t, out); string(got) != "PRECIOUS" {
		t.Errorf("the previous output is now %q", got)
	}
}

// Nothing is left next to the output when the conversion fails, and a file
// that did not exist is not created.
func TestFailedWriteLeavesNoFiles(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := filepath.Join(dir, "out.pdf")

	code, _, _ := inProcess(t, "", "--xmp-metadata", filepath.Join(dir, "missing.xmp"), in, out)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	assertFiles(t, dir, "in.html")
}

func TestSuccessfulWriteReplacesTheOutputAndLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := writeFile(t, dir, "out.pdf", "OLD")

	if code, _, stderr := inProcess(t, "", in, out); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if got := readPDF(t, out); !bytes.HasPrefix(got, []byte("%PDF-")) {
		t.Errorf("the output starts with %q", got[:min(len(got), 8)])
	}
	assertFiles(t, dir, "in.html", "out.pdf")
}

func TestOutputToADirectoryFails(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	target := filepath.Join(dir, "d")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := inProcess(t, "", in, target)
	if code != 1 || !bytes.HasPrefix(stderr, []byte("pdfgen: ")) {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	assertFiles(t, dir, "d", "in.html")
	assertFiles(t, target)
}

func TestOutputInAMissingDirectoryNamesTheOutput(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := filepath.Join(dir, "no", "such", "out.pdf")
	code, _, stderr := inProcess(t, "", in, out)
	if code != 1 || !bytes.Contains(stderr, []byte(out)) || bytes.Contains(stderr, []byte(".tmp")) {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// assertFiles checks the names in a directory.
func assertFiles(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%s holds %v, want %v", dir, got, want)
	}
}
