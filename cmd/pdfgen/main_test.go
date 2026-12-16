package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// command returns the path of the compiled command, built on first use:
// the tests that do not run it, and each worker process of a fuzz test,
// start without compiling it.
var command = sync.OnceValues(func() (string, error) {
	path := filepath.Join(buildDir, "pdfgen")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", path, ".").CombinedOutput(); err != nil {
		return "", fmt.Errorf("build the command: %v\n%s", err, out)
	}
	return path, nil
})

// buildDir holds the compiled command for the duration of the tests.
var buildDir string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "pdfgen-cmd-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	buildDir = dir
	return m.Run()
}

// binary returns the compiled command, or fails the test.
func binary(t testing.TB) string {
	t.Helper()
	path, err := command()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// fileURL returns the file: URL of an absolute path, with the leading
// slash that a Windows drive path needs before its letter.
func fileURL(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

type result struct {
	stdout, stderr []byte
	exit           int
}

// runCmd runs the command with the given standard input.
func runCmd(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binary(t), args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := result{stdout: stdout.Bytes(), stderr: stderr.Bytes()}
	if exitErr, ok := err.(*exec.ExitError); ok {
		res.exit = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run %s: %v", binary(t), err)
	}
	return res
}

func parsePDF(t *testing.T, data []byte) *model.Context {
	t.Helper()
	api.DisableConfigDir()
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	ctx, err := api.ReadValidateAndOptimize(bytes.NewReader(data), conf)
	if err != nil {
		t.Fatalf("PDF parser rejects the output: %v", err)
	}
	return ctx
}

func readPDF(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func mediaBox(width, height string) []byte {
	return []byte(fmt.Sprintf("/MediaBox [0 0 %s %s]", width, height))
}

const page = `<!doctype html><title>Command test</title>
<style>@page { size: 80px 40px; margin: 0 }</style><div></div>`

func TestConvertsAFileToAFile(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := filepath.Join(dir, "out.pdf")

	res := runCmd(t, "", in, out)
	if res.exit != 0 || len(res.stderr) != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	if len(res.stdout) != 0 {
		t.Errorf("wrote %d bytes to standard output", len(res.stdout))
	}
	data := readPDF(t, out)
	ctx := parsePDF(t, data)
	if ctx.PageCount != 1 || ctx.Title != "Command test" {
		t.Errorf("page count = %d, title = %q", ctx.PageCount, ctx.Title)
	}
}

func TestConvertsRenderedText(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", `<!doctype html><title>Text</title><h1>Hello</h1><p>Some paragraph of text.</p>`)
	out := filepath.Join(dir, "out.pdf")
	if res := runCmd(t, "", in, out); res.exit != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	if got := parsePDF(t, readPDF(t, out)).PageCount; got != 1 {
		t.Errorf("page count = %d, want 1", got)
	}
}

func TestStandardInputAndOutput(t *testing.T) {
	res := runCmd(t, page, "-", "-", "--uncompressed-pdf")
	if res.exit != 0 || len(res.stderr) != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	if got := parsePDF(t, res.stdout).Title; got != "Command test" {
		t.Errorf("title = %q", got)
	}
	if !bytes.Contains(res.stdout, mediaBox("60", "30")) {
		t.Errorf("PDF has no %s", mediaBox("60", "30"))
	}
}

func TestBaseURLOption(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "style.css", `@page { size: 60px 30px; margin: 0 }`)
	const doc = `<link rel="stylesheet" href="style.css">`

	res := runCmd(t, doc, "-u", dir+"/", "-", "-", "--uncompressed-pdf")
	if res.exit != 0 || len(res.stderr) != 0 {
		t.Fatalf("with a base URL: exit %d, stderr %q", res.exit, res.stderr)
	}
	if !bytes.Contains(res.stdout, mediaBox("45", "22.5")) {
		t.Errorf("the stylesheet was not applied: PDF has no %s", mediaBox("45", "22.5"))
	}

	res = runCmd(t, doc, "-", "-", "--uncompressed-pdf")
	if res.exit != 0 {
		t.Fatalf("without a base URL: exit %d, stderr %q", res.exit, res.stderr)
	}
	if bytes.Contains(res.stdout, mediaBox("45", "22.5")) {
		t.Error("a stylesheet was loaded without a base URL")
	}
	if !bytes.Contains(res.stderr, []byte("style.css")) {
		t.Errorf("stderr does not report the stylesheet: %q", res.stderr)
	}
}

func TestStylesheetOption(t *testing.T) {
	dir := t.TempDir()
	size := writeFile(t, dir, "size.css", `@page { size: 60px 30px }`)
	margin := writeFile(t, dir, "margin.css", `@page { margin: 0 }`)

	tests := []struct {
		name string
		args []string
	}{
		{"both given with -s", []string{"-s", size, "-s", margin}},
		{"long name and a URL", []string{"--stylesheet", fileURL(size), "--stylesheet=" + margin}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(tt.args, "-", "-", "--uncompressed-pdf")
			res := runCmd(t, "<div>", args...)
			if res.exit != 0 || len(res.stderr) != 0 {
				t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
			}
			if !bytes.Contains(res.stdout, mediaBox("45", "22.5")) {
				t.Errorf("PDF has no %s", mediaBox("45", "22.5"))
			}
		})
	}
}

func TestMediaTypeOption(t *testing.T) {
	const doc = `<style media="screen">@page { size: 200px 200px; margin: 0 }</style>
		<style media="print">@page { size: 100px 100px; margin: 0 }</style>`
	tests := []struct {
		args []string
		box  []byte
	}{
		{nil, mediaBox("75", "75")},
		{[]string{"-m", "screen"}, mediaBox("150", "150")},
		{[]string{"--media-type", "print"}, mediaBox("75", "75")},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			res := runCmd(t, doc, append(tt.args, "-", "-", "--uncompressed-pdf")...)
			if res.exit != 0 {
				t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
			}
			if !bytes.Contains(res.stdout, tt.box) {
				t.Errorf("PDF has no %s", tt.box)
			}
		})
	}
}

func TestZoomOption(t *testing.T) {
	for _, arg := range [][]string{{"-z", "2"}, {"--zoom", "2"}, {"--zoom=2"}} {
		t.Run(strings.Join(arg, " "), func(t *testing.T) {
			res := runCmd(t, page, append(arg, "-", "-", "--uncompressed-pdf")...)
			if res.exit != 0 {
				t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
			}
			if !bytes.Contains(res.stdout, mediaBox("120", "60")) {
				t.Errorf("PDF has no %s", mediaBox("120", "60"))
			}
		})
	}
}

func TestUncompressedPDFOption(t *testing.T) {
	const doc = `<style>@page { size: 50px; margin: 0 }</style><div style="height: 10px; background: red"></div>`
	compressed := runCmd(t, doc, "-", "-")
	plain := runCmd(t, doc, "--uncompressed-pdf", "-", "-")
	if compressed.exit != 0 || plain.exit != 0 {
		t.Fatalf("exit %d and %d", compressed.exit, plain.exit)
	}
	if !bytes.Contains(compressed.stdout, []byte("/FlateDecode")) {
		t.Error("the default PDF is not compressed")
	}
	if bytes.Contains(plain.stdout, []byte("/FlateDecode")) {
		t.Error("the PDF made with --uncompressed-pdf has compressed streams")
	}
}

func TestOptionsMayFollowTheArguments(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := filepath.Join(dir, "out.pdf")
	tests := []struct {
		name string
		args []string
	}{
		{"after", []string{in, out, "-z", "2", "--uncompressed-pdf"}},
		{"between", []string{in, "-z", "2", out, "--uncompressed-pdf"}},
		{"after a terminator", []string{"-z", "2", "--uncompressed-pdf", "--", in, out}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if res := runCmd(t, "", tt.args...); res.exit != 0 {
				t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
			}
			if data := readPDF(t, out); !bytes.Contains(data, mediaBox("120", "60")) {
				t.Errorf("PDF has no %s", mediaBox("120", "60"))
			}
			os.Remove(out)
		})
	}
}

func TestWarningsGoToStandardError(t *testing.T) {
	const doc = `<style>@page { size: 50px; margin: 0 }</style><img src="missing.png">`
	tests := []struct {
		name       string
		args       []string
		wantStderr []string
		noStderr   bool
	}{
		{"default", nil, []string{"Failed to load image"}, false},
		{"quiet", []string{"-q"}, nil, true},
		{"verbose", []string{"--verbose"}, []string{"Failed to load image", "Step 5"}, false},
	}
	dir := t.TempDir()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runCmd(t, doc, append(tt.args, "-u", dir+"/", "-", "-")...)
			if res.exit != 0 {
				t.Fatalf("a warning changed the exit status to %d", res.exit)
			}
			parsePDF(t, res.stdout)
			if tt.noStderr && len(res.stderr) != 0 {
				t.Errorf("stderr = %q, want nothing", res.stderr)
			}
			for _, want := range tt.wantStderr {
				if !bytes.Contains(res.stderr, []byte(want)) {
					t.Errorf("stderr has no %q: %q", want, res.stderr)
				}
			}
		})
	}
}

func TestRenderErrorsExitWithStatusOne(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	missing := filepath.Join(dir, "missing.html")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"negative zoom", []string{"-z", "-1", in, "-"}, "zoom"},
		{"missing input", []string{missing, "-"}, "missing.html"},
		{"missing stylesheet", []string{"-s", filepath.Join(dir, "missing.css"), in, "-"}, "missing.css"},
		{"missing output directory", []string{in, filepath.Join(dir, "no", "such", "out.pdf")}, "out.pdf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runCmd(t, "", tt.args...)
			if res.exit != 1 {
				t.Errorf("exit status = %d, want 1", res.exit)
			}
			if !bytes.HasPrefix(res.stderr, []byte("pdfgen: ")) || !bytes.Contains(res.stderr, []byte(tt.want)) {
				t.Errorf("stderr = %q, want a message with %q", res.stderr, tt.want)
			}
			if len(res.stdout) != 0 {
				t.Errorf("wrote %d bytes to standard output", len(res.stdout))
			}
		})
	}
}

func TestFailedConversionLeavesNoOutputFile(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	out := filepath.Join(dir, "out.pdf")
	if res := runCmd(t, "", "-z", "-1", in, out); res.exit != 1 {
		t.Fatalf("exit status = %d, want 1", res.exit)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a failed conversion left an output file")
	}
}

func TestVersionAndHelp(t *testing.T) {
	res := runCmd(t, "", "--version")
	if res.exit != 0 || !bytes.HasPrefix(res.stdout, []byte("pdfgen ")) {
		t.Errorf("--version: exit %d, stdout %q", res.exit, res.stdout)
	}
	for _, flag := range []string{"-h", "--help"} {
		res = runCmd(t, "", flag)
		if res.exit != 0 || !bytes.HasPrefix(res.stdout, []byte("usage: pdfgen")) {
			t.Errorf("%s: exit %d, stdout %q", flag, res.exit, res.stdout)
		}
	}
}

func TestVersionIncludesCommit(t *testing.T) {
	previous := commit
	commit = "0123456789abcdef"
	t.Cleanup(func() { commit = previous })
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("version exited %d: %s", code, &stderr)
	}
	if !strings.Contains(stdout.String(), "(commit 0123456789abcdef)") {
		t.Fatalf("missing commit in %q", &stdout)
	}
}

func TestPresentationalHintsOption(t *testing.T) {
	const doc = `<body bgcolor="#ff0000">`
	const red = "1 0 0 rg"
	for _, arg := range []string{"", "-p", "--presentational-hints"} {
		t.Run(arg, func(t *testing.T) {
			args := []string{"--uncompressed-pdf", "-", "-"}
			if arg != "" {
				args = append([]string{arg}, args...)
			}
			res := runCmd(t, doc, args...)
			if res.exit != 0 {
				t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
			}
			if got, want := bytes.Contains(res.stdout, []byte(red)), arg != ""; got != want {
				t.Errorf("page painted red: %v, want %v", got, want)
			}
		})
	}
}

func TestOutputIntentOption(t *testing.T) {
	res := runCmd(t, `<div style="color: red">test`, "--uncompressed-pdf", "--output-intent=srgb", "-", "-")
	if res.exit != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	for _, want := range []string{"sRGB", "/OutputIntents", "/GTS_PDFX"} {
		if !bytes.Contains(res.stdout, []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
}

// latin1 encodes s in ISO-8859-1.
func latin1(s string) string {
	encoded := make([]byte, 0, len(s))
	for _, r := range s {
		encoded = append(encoded, byte(r))
	}
	return string(encoded)
}

func TestCustomMetadataOption(t *testing.T) {
	tests := []struct {
		name, html string
		want       []string
		absent     []string
	}{
		{"ascii name", `<meta name=key content=value />`, []string{"/key", "value"}, nil},
		{"name without ascii", latin1(`<meta name=é content=value />`), nil, []string{"value"}},
		{"partly ascii name", latin1(`<meta name=a.b/céd0 content=value />`), []string{"/abcd0", "value"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runCmd(t, tt.html, "--custom-metadata", "--uncompressed-pdf", "-", "-")
			if res.exit != 0 {
				t.Fatalf("exit status = %d, stderr %q", res.exit, res.stderr)
			}
			for _, want := range tt.want {
				if !bytes.Contains(res.stdout, []byte(want)) {
					t.Errorf("PDF has no %q", want)
				}
			}
			for _, absent := range tt.absent {
				if bytes.Contains(res.stdout, []byte(absent)) {
					t.Errorf("PDF has %q", absent)
				}
			}
		})
	}

	res := runCmd(t, `<meta name=key content=value />`, "--uncompressed-pdf", "-", "-")
	if bytes.Contains(res.stdout, []byte("/key")) {
		t.Error("PDF has custom metadata without --custom-metadata")
	}
}

func TestXMPMetadataOption(t *testing.T) {
	dir := t.TempDir()
	xmp := writeFile(t, dir, "meta.xmp", "<x:custom/>")
	res := runCmd(t, page, "--xmp-metadata", xmp, "-", "-")
	if res.exit != 0 {
		t.Errorf("exit status = %d, stderr %q", res.exit, res.stderr)
	}
	parsePDF(t, res.stdout)

	res = runCmd(t, page, "--xmp-metadata", filepath.Join(dir, "missing.xmp"), "-", "-")
	if res.exit != 1 {
		t.Errorf("exit status with a missing file = %d, want 1", res.exit)
	}
	if !bytes.Contains(res.stderr, []byte("missing.xmp")) {
		t.Errorf("stderr %q does not name the missing file", res.stderr)
	}
	if len(res.stdout) != 0 {
		t.Errorf("wrote %d bytes to standard output", len(res.stdout))
	}
}

func TestPDFFormsFlag(t *testing.T) {
	res := runCmd(t, `<input>`, "--pdf-forms", "--uncompressed-pdf", "-", "-")
	if res.exit != 0 {
		t.Fatalf("exit status = %d: %s", res.exit, res.stderr)
	}
	for _, want := range []string{"AcroForm", "/Tx", "/V ()"} {
		if !bytes.Contains(res.stdout, []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
	res = runCmd(t, `<input>`, "--uncompressed-pdf", "-", "-")
	if bytes.Contains(res.stdout, []byte("AcroForm")) {
		t.Error("PDF without --pdf-forms has an AcroForm")
	}
}

func TestPDFTagsFlag(t *testing.T) {
	res := runCmd(t, `<html lang=en><article>test`, "--pdf-tags", "--uncompressed-pdf", "-", "-")
	if res.exit != 0 {
		t.Fatalf("exit status = %d: %s", res.exit, res.stderr)
	}
	for _, want := range []string{"/StructTreeRoot", "/Art"} {
		if !bytes.Contains(res.stdout, []byte(want)) {
			t.Errorf("PDF has no %q", want)
		}
	}
	res = runCmd(t, `<html lang=en><article>test`, "--uncompressed-pdf", "-", "-")
	if bytes.Contains(res.stdout, []byte("/StructTreeRoot")) {
		t.Error("PDF without --pdf-tags has a structure tree")
	}
}

func TestCompressionLevelOption(t *testing.T) {
	doc := strings.Repeat("<p>The quick brown fox jumps over the lazy dog.</p>", 300)
	sizes := map[string]int{}
	for _, level := range []string{"1", "6", "9"} {
		res := runCmd(t, doc, "--compression-level", level, "--pdf-identifier", "id", "-", "-")
		if res.exit != 0 {
			t.Fatalf("level %s: exit %d: %s", level, res.exit, res.stderr)
		}
		sizes[level] = len(res.stdout)
	}
	if sizes["1"] <= sizes["9"] {
		t.Errorf("sizes by level %v: level 1 should be larger than level 9", sizes)
	}
	for _, level := range []string{"0", "10", "-1", "x"} {
		res := runCmd(t, doc, "--compression-level", level, "-", "-")
		if res.exit != 2 {
			t.Errorf("level %s: exit %d, want 2", level, res.exit)
		}
	}
}
