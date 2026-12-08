package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// inProcess runs the command in this process, which the coverage of the
// command needs, with the given standard input.
func inProcess(t *testing.T, stdin string, args ...string) (code int, stdout, stderr []byte) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.Bytes(), errOut.Bytes()
}

func TestRunPrintsHelpInfoAndVersion(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want []string
	}{
		{[]string{"-h"}, []string{"usage: pdfgen", "positional arguments:", "--stylesheet STYLESHEET", "can be repeated"}},
		{[]string{"--help", "--bogus"}, []string{"usage: pdfgen"}},
		{[]string{"--version"}, []string{"pdfgen ", "(commit "}},
		{[]string{"-i"}, []string{"System: ", "Machine: ", "pdfgen version: ", "Go version: ", "Commit: "}},
	} {
		code, stdout, stderr := inProcess(t, "", tt.args...)
		if code != 0 || len(stderr) != 0 {
			t.Errorf("%v: exit %d, stderr %q", tt.args, code, stderr)
		}
		for _, w := range tt.want {
			if !bytes.Contains(stdout, []byte(w)) {
				t.Errorf("%v: output lacks %q:\n%s", tt.args, w, stdout)
			}
		}
	}
}

func TestRunUsageErrorsExitWithTwoAndPrintTheUsage(t *testing.T) {
	for _, args := range [][]string{
		nil, {"only-one"}, {"a", "b", "c"}, {"-z"}, {"-v", "-q", "a", "b"}, {"--pdf", "a", "b"},
		{"--pdf-variant", "nope", "a", "b"}, {"-z", "1e999", "a", "b"}, {"-z", "nan", "a", "b"},
		{"-z", "10001", "a", "b"}, {"-z", "0.0001", "a", "b"}, {"-j", "x", "a", "b"}, {"-pz", "a", "b"},
		{"-p=1", "a", "b"}, {"--pdf-forms=1", "a", "b"}, {"-x", "a", "b"}, {"a", "b", "--", "c"},
	} {
		code, stdout, stderr := inProcess(t, "", args...)
		if code != 2 || len(stdout) != 0 ||
			!bytes.HasPrefix(stderr, []byte("usage: pdfgen")) || !bytes.Contains(stderr, []byte("pdfgen: error: ")) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
}

func TestRunConvertsStandardInputToStandardOutput(t *testing.T) {
	for _, args := range [][]string{{"-", "-"}, {"--", "-", "-"}, {"-q", "-", "--", "-"}} {
		code, stdout, stderr := inProcess(t, page, args...)
		if code != 0 || len(stderr) != 0 {
			t.Fatalf("%q: exit %d, stderr %q", args, code, stderr)
		}
		if ctx := parsePDF(t, stdout); ctx.Title != "Command test" {
			t.Errorf("%q: title %q", args, ctx.Title)
		}
	}
}

// After -- every word is an argument, even one that looks like an option.
func TestRunArgumentsAfterTheSeparatorAreFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "-in.html", page)
	t.Chdir(dir)
	if code, _, stderr := inProcess(t, "", "--", "-in.html", "-out.pdf"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	parsePDF(t, readPDF(t, filepath.Join(dir, "-out.pdf")))
}

func TestRunWarningsAndLogLevels(t *testing.T) {
	const html = `<!doctype html><style>p { no-such-property: 1 }</style><p>x`
	for _, tt := range []struct {
		flag    string
		warning bool
		info    bool
		source  bool
	}{
		{"", true, false, false},
		{"-v", true, true, false},
		{"-d", true, true, true},
		{"-q", false, false, false},
	} {
		args := []string{"-", "-"}
		if tt.flag != "" {
			args = append([]string{tt.flag}, args...)
		}
		code, _, stderr := inProcess(t, html, args...)
		if code != 0 {
			t.Fatalf("%q: exit %d, stderr %q", tt.flag, code, stderr)
		}
		out := string(stderr)
		if has := strings.Contains(out, "no-such-property"); has != tt.warning {
			t.Errorf("%q: warning shown = %v: %q", tt.flag, has, out)
		}
		if has := strings.Contains(out, "Step 1 - Parsing HTML"); has != tt.info {
			t.Errorf("%q: progress shown = %v: %q", tt.flag, has, out)
		}
		if has := regexp.MustCompile(`WARNING: pdfgen \S+\.go:\d+ \(\S+\): `).MatchString(out); has != tt.source {
			t.Errorf("%q: source of the messages shown = %v: %q", tt.flag, has, out)
		}
	}
}

func TestRunOptionsReachTheDocument(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "sheet.css", `@page { size: 50px 60px; margin: 0 }`)
	writeFile(t, dir, "note.txt", "attached text")
	in := writeFile(t, dir, "in.html", `<!doctype html><title>t</title><p>x`)
	out := filepath.Join(dir, "out.pdf")
	code, _, stderr := inProcess(t, "", "-s", filepath.Join(dir, "sheet.css"), "-a", filepath.Join(dir, "note.txt"),
		"--attachment-relationship", "Data", "--pdf-identifier", "id", "-j", "0", "-D", "72", "-z", "2",
		"--optimize-images", "--full-fonts", "--hinting", "--pdf-forms", "--pdf-tags", "--custom-metadata",
		"-c", filepath.Join(dir, "cache"), "-m", "print", "-e", "utf-8", "-p", "-t", "5", "--no-http-redirects",
		"--fail-on-http-errors", "--http-header", "X-A: b", "--allowed-protocols", "file,data", "--uncompressed-pdf",
		"--output-intent", "srgb", "--pdf-version", "1.7", "-u", fileURL(dir)+"/", in, out)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	data := readPDF(t, out)
	for _, want := range []string{"/MediaBox [0 0 75 90]", "/Filespec", "(note.txt)"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("the PDF lacks %q", want)
		}
	}
	assertFiles(t, dir, "in.html", "note.txt", "out.pdf", "sheet.css")
}

func TestRunMissingFilesExitWithOne(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	missing := filepath.Join(dir, "missing")
	for _, args := range [][]string{
		{missing, "-"},
		{"-s", missing, in, "-"},
		{"-c", filepath.Join(in, "sub"), in, "-"}, // a cache folder below a file
		{"--http-header", "no-colon", in, "-"},
		{"--pdf-version", "abc", in, "-"},
		{"-D", "-3", in, "-"},
	} {
		code, stdout, stderr := inProcess(t, "", args...)
		if code != 1 || len(stdout) != 0 || !bytes.HasPrefix(stderr, []byte("pdfgen: ")) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
}

// A standard output that fails after the rendering is reported, with no
// partial file anywhere.
func TestRunStandardOutputWriteFailure(t *testing.T) {
	var errOut bytes.Buffer
	code := run([]string{"-", "-"}, strings.NewReader(page), failingWriter{}, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "write PDF") {
		t.Errorf("exit %d, stderr %q", code, errOut.String())
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestFetcherOptions(t *testing.T) {
	parse := func(args ...string) *config {
		t.Helper()
		cfg, err := parseArgs(append(args, "in", "out"))
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	f, err := newFetcher(parse("-t", "7", "--no-http-redirects", "--fail-on-http-errors",
		"--http-header", "A: 1", "--http-header", "A: 2", "--http-header", "B:x:y"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Timeout != 7*time.Second || f.AllowRedirects || !f.FailOnErrors {
		t.Errorf("timeout %v, redirects %v, fail %v", f.Timeout, f.AllowRedirects, f.FailOnErrors)
	}
	if got := strings.TrimSpace(f.Header.Get("A")); got != "2" {
		t.Errorf("repeated header: A = %q, want the last value", got)
	}
	if got := f.Header.Get("B"); got != "x:y" {
		t.Errorf("B = %q, want everything after the first colon", got)
	}
	if _, err := newFetcher(parse("--http-header", "oops")); err == nil {
		t.Error("a header without a colon was accepted")
	}
	f, _ = newFetcher(parse("-t", "-3"))
	if f.Timeout != time.Nanosecond {
		t.Errorf("negative timeout = %v, want no time at all", f.Timeout)
	}
}
