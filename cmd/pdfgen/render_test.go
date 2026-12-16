package main

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

const (
	hintedFont = "../../internal/pdf/fonts/subset/testdata/hinted.otf"
	testFont   = "../../testdata/resources/testfont.otf"
)

func copyFile(t *testing.T, from, dir, name string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, name, string(data))
}

// apiPDF renders html with the public API, as the command does with the
// default options, and returns the bytes of the file.
func apiPDF(t *testing.T, html []byte, base string, opts pdfgen.Options, source ...pdfgen.SourceOption) []byte {
	t.Helper()
	h, err := pdfgen.HTMLFromString(string(html), append([]pdfgen.SourceOption{pdfgen.WithBaseURL(base)}, source...)...)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := h.WritePDF(&out, opts); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// fontSheet declares the font of the tests as the one of the whole document.
func fontSheet(t *testing.T, dir string) string {
	t.Helper()
	copyFile(t, testFont, dir, "testfont.otf")
	return writeFile(t, dir, "testfont.css", `@font-face { font-family: testfont; src: url(testfont.otf) }
body { font-family: testfont }`)
}

func TestCommandLineRender(t *testing.T) {
	// The name of an image in the PDF comes from its URL, so the directory
	// must not go through a link: the command would see another path.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	css := []byte(`
        @page { margin: 2px; size: 8px }
        @media screen { img { transform: rotate(-90deg) } }
        body { margin: 0; font-size: 0 }
    `)
	html := []byte(`<body><img src=pattern.png>`)
	combined := append(append([]byte("<style>"), css...), append([]byte("</style>"), html...)...)
	linked := append([]byte("<link rel=stylesheet href=style.css>"), html...)
	notOptimized := []byte(`<body>a<img src="not-optimized.jpg">`)

	copyFile(t, testutil.ResourcePath(t, "pattern.png"), dir, "pattern.png")
	copyFile(t, testutil.ResourcePath(t, "not-optimized.jpg"), dir, "not-optimized.jpg")
	copyFile(t, hintedFont, dir, "hinted.otf")

	// The reference files, made by the API in this process.
	base := filepath.Join(dir, "dummy.html")
	pdfBytes := apiPDF(t, combined, base, pdfgen.Options{})
	rotatedPDFBytes := apiPDF(t, combined, base, pdfgen.Options{}, pdfgen.WithMediaType("screen"))

	writeFile(t, dir, "no_css.html", string(html))
	writeFile(t, dir, "combined.html", string(combined))
	utf16, err := utf16BE(string(combined))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "combined-UTF-16BE.html", utf16)
	writeFile(t, dir, "linked.html", string(linked))
	writeFile(t, dir, "not_optimized.html", string(notOptimized))
	writeFile(t, dir, "style.css", string(css))
	run := func(stdin string, args ...string) []byte {
		t.Helper()
		return mustRun(t, dir, stdin, args...).stdout
	}
	read := func(name string) []byte { return readPDF(t, filepath.Join(dir, name)) }
	same := func(name string, want []byte) {
		t.Helper()
		if got := read(name); !bytes.Equal(got, want) {
			t.Errorf("%s differs from the reference (%d bytes, want %d)", name, len(got), len(want))
		}
	}

	t.Run("files", func(t *testing.T) {
		run("", "combined.html", "out2.pdf")
		same("out2.pdf", pdfBytes)

		run("", "combined-UTF-16BE.html", "out3.pdf", "--encoding", "UTF-16BE")
		same("out3.pdf", pdfBytes)

		run("", filepath.Join(dir, "combined.html"), "out4.pdf")
		same("out4.pdf", pdfBytes)

		run("", fileURL(filepath.Join(dir, "combined.html")), "out5.pdf")
		same("out5.pdf", pdfBytes)
	})

	t.Run("debug with a linked stylesheet", func(t *testing.T) {
		res := mustRun(t, dir, "", "linked.html", "--debug", "out6.pdf") // relative URLs
		same("out6.pdf", pdfBytes)
		if len(res.stderr) == 0 {
			t.Error("--debug wrote no messages")
		}
	})

	t.Run("verbose and quiet", func(t *testing.T) {
		verbose := mustRun(t, dir, "", "combined.html", "--verbose", "out7")
		quiet := mustRun(t, dir, "", "combined.html", "--quiet", "out8")
		same("out7", pdfBytes)
		same("out8", pdfBytes)
		if len(verbose.stderr) == 0 || len(quiet.stderr) != 0 {
			t.Errorf("verbose stderr %q, quiet stderr %q", verbose.stderr, quiet.stderr)
		}
	})

	t.Run("stylesheet option", func(t *testing.T) {
		run("", "no_css.html", "out9.pdf")
		run("", "no_css.html", "out10.pdf", "-s", "style.css")
		if bytes.Equal(read("out9.pdf"), pdfBytes) {
			t.Error("the document without styles renders like the styled one")
		}
		same("out10.pdf", pdfBytes)
	})

	t.Run("standard streams", func(t *testing.T) {
		if got := run("", "combined.html", "-"); !bytes.Equal(got, pdfBytes) {
			t.Error("standard output differs from the reference")
		}
		run(string(combined), "-", "out11.pdf")
		same("out11.pdf", pdfBytes)
		if got := run(string(combined), "-", "-"); !bytes.Equal(got, pdfBytes) {
			t.Error("standard input and output differ from the reference")
		}
	})

	t.Run("media type", func(t *testing.T) {
		run("", "combined.html", "out13.pdf", "--media-type", "screen")
		run("", "combined.html", "out12.pdf", "-m", "screen")
		run("", "linked.html", "out14.pdf", "-m", "screen")
		same("out12.pdf", rotatedPDFBytes)
		same("out13.pdf", rotatedPDFBytes)
		same("out14.pdf", rotatedPDFBytes)
	})

	t.Run("image and font options", func(t *testing.T) {
		// The font of the document has hints, so that the sizes do not
		// depend on the default font of the system.
		fonts := writeFile(t, dir, "hinted.css", `@font-face { font-family: hinted; src: url(hinted.otf) }
body { font-family: hinted }`)
		env := []string{"SOURCE_DATE_EPOCH=0"}
		render := func(out string, args ...string) {
			t.Helper()
			args = append([]string{"-s", fonts, "not_optimized.html", out}, args...)
			if res := runIn(t, dir, env, "", args...); res.exit != 0 {
				t.Fatalf("pdfgen %s: exit %d, stderr %q", strings.Join(args, " "), res.exit, res.stderr)
			}
		}
		render("out15.pdf")
		render("out16.pdf", "--optimize-images")
		render("out17.pdf", "--optimize-images", "-j", "10")
		render("out18.pdf", "--optimize-images", "-j", "10", "-D", "1")
		render("out19.pdf", "--hinting")
		render("out20.pdf", "--full-fonts")
		render("out21.pdf", "--full-fonts", "--uncompressed-pdf")
		render("out22.pdf", "-c", dir)
		size := func(n int) int { return len(read("out" + strconv.Itoa(n) + ".pdf")) }
		if !(size(18) < size(17) && size(17) < size(16) && size(16) < size(15) &&
			size(15) < size(19) && size(19) < size(20) && size(20) < size(21)) {
			t.Errorf("sizes out18..out21 = %d %d %d %d %d %d %d, want them to grow",
				size(18), size(17), size(16), size(15), size(19), size(20), size(21))
		}
		same("out22.pdf", read("out15.pdf"))
	})

	t.Run("attachments", func(t *testing.T) {
		for _, tt := range []struct {
			args []string
			want int
		}{
			{[]string{"combined.html"}, 0},
			{[]string{"combined.html"}, 0},
			{[]string{"-a", "pattern.png", "combined.html"}, 1},
			{[]string{"-a", "style.css", "-a", "pattern.png", "combined.html"}, 2},
		} {
			args := append([]string{"--uncompressed-pdf"}, tt.args...)
			got := run("", append(args, "-")...)
			if n := bytes.Count(got, []byte("Filespec")); n != tt.want {
				t.Errorf("%v: %d embedded files, want %d", tt.args, n, tt.want)
			}
		}
	})

	t.Run("attachment relationship flag", func(t *testing.T) {
		got := run("", "-a", "pattern.png", "-a", "style.css", "--attachment-relationship", "Data",
			"--uncompressed-pdf", "combined.html", "-")
		if !bytes.Contains(got, []byte("pattern.png")) || !bytes.Contains(got, []byte("style.css")) {
			t.Error("the PDF lacks an attached file")
		}
	})

	t.Run("timeout", func(t *testing.T) {
		run("", "combined.html", "out23.pdf", "--timeout", "30")
		same("out23.pdf", pdfBytes)
	})

	t.Run("subdirectory", func(t *testing.T) {
		sub := filepath.Join(dir, "subdirectory")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		res := mustRun(t, sub, string(combined), "-", "-")
		if lines := stderrLines(res); len(lines) != 1 || !strings.HasPrefix(lines[0], "ERROR: Failed to load image") {
			t.Errorf("stderr = %q", res.stderr)
		}
		if !bytes.HasPrefix(res.stdout, []byte("%PDF")) {
			t.Errorf("stdout = %.20q", res.stdout)
		}

		res = mustRun(t, sub, string(combined), "--base-url=", "-", "-")
		if lines := stderrLines(res); len(lines) != 1 || !strings.HasPrefix(lines[0], "ERROR: Relative URI reference without a base URI") {
			t.Errorf("stderr = %q", res.stderr)
		}
		if !bytes.HasPrefix(res.stdout, []byte("%PDF")) {
			t.Errorf("stdout = %.20q", res.stdout)
		}

		res = mustRun(t, sub, string(combined), "--base-url", "..", "-", "-")
		if !bytes.Equal(res.stdout, pdfBytes) {
			t.Error("--base-url .. differs from the reference")
		}
	})

	t.Run("information", func(t *testing.T) {
		if res := runCmd(t, "", "--info"); res.exit != 0 {
			t.Errorf("--info: exit %d", res.exit)
		}
		if res := runCmd(t, "", "--version"); res.exit != 0 {
			t.Errorf("--version: exit %d", res.exit)
		}
	})
}

func TestPDFIdentifierOption(t *testing.T) {
	res := mustRun(t, t.TempDir(), "test", "--pdf-identifier=abc", "--uncompressed-pdf", "-", "-")
	if !bytes.Contains(res.stdout, []byte("abc")) {
		t.Error("the PDF does not contain the identifier")
	}
	if len(res.stderr) != 0 {
		t.Errorf("stderr = %q", res.stderr)
	}
}

func TestPDFVersionOption(t *testing.T) {
	res := mustRun(t, t.TempDir(), "test", "--pdf-version=1.4", "--uncompressed-pdf", "-", "-")
	if !bytes.Contains(res.stdout, []byte("PDF-1.4")) {
		t.Errorf("the PDF does not have the version: %.20q", res.stdout)
	}
	if len(res.stderr) != 0 {
		t.Errorf("stderr = %q", res.stderr)
	}
}

func TestFontNameOptionKeepsTheFamily(t *testing.T) {
	dir := t.TempDir()
	sheet := fontSheet(t, dir)
	res := mustRun(t, dir, `<div style="font-family:testfont">test`, "-s", sheet, "--uncompressed-pdf", "-", "-")
	if !bytes.Contains(res.stdout, []byte("+testfont/")) {
		t.Error("the PDF does not contain +testfont/")
	}
	if len(res.stderr) != 0 {
		t.Errorf("stderr = %q", res.stderr)
	}
}

func TestFullFontsToUnicodeBlocksFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	sheet := fontSheet(t, dir)
	res := mustRun(t, dir, "test", "-s", sheet, "--uncompressed-pdf", "--full-fonts", "-", "-")
	matches := regexp.MustCompile(`(\d+) beginbfchar`).FindAllSubmatch(res.stdout, -1)
	if len(matches) == 0 {
		t.Fatal("no beginbfchar block in the PDF")
	}
	for _, m := range matches {
		if n, _ := strconv.Atoi(string(m[1])); n > 100 {
			t.Errorf("beginbfchar block of %d entries, want at most 100", n)
		}
	}
	if len(res.stderr) != 0 {
		t.Errorf("stderr = %q", res.stderr)
	}
}

func TestRightToLeftToUnicodeFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	sheet := fontSheet(t, dir)
	res := mustRun(t, dir, `<div style="font-family: testfont">اب`, "-s", sheet, "--uncompressed-pdf", "-e", "utf-8", "-", "-")
	// Glyph identifiers are assigned in order of use, so the test checks
	// that the glyph of each letter maps back to it.
	cids := map[string]string{}
	for _, m := range regexp.MustCompile(`<([0-9a-f]{4})> <([0-9a-f]{4,})>`).FindAllSubmatch(res.stdout, -1) {
		cids[string(m[2])] = string(m[1])
	}
	if cids["0627"] == "" || cids["0628"] == "" {
		t.Errorf("ToUnicode maps no glyph to U+0627 (%q) or U+0628 (%q)", cids["0627"], cids["0628"])
	}
	if len(res.stderr) != 0 {
		t.Errorf("stderr = %q", res.stderr)
	}
}

// The ligature of lam and alef is one glyph that stands for two characters:
// its ToUnicode entry maps it to both, in logical order.
func TestRightToLeftLigatureToUnicodeFromTheCommandLine(t *testing.T) {
	res := mustRun(t, t.TempDir(), `<div style="font-family: DejaVu Sans, sans">لا`, "--uncompressed-pdf", "-e", "utf-8", "-", "-")
	if !bytes.Contains(res.stdout, []byte("<06270644>")) {
		t.Errorf("ToUnicode does not map the ligature to <06270644>:\n%s",
			regexp.MustCompile(`<[0-9a-f]{4}> <[0-9a-f]{4,}>`).FindAll(res.stdout, -1))
	}
	if len(res.stderr) != 0 {
		t.Errorf("stderr = %q", res.stderr)
	}
}

func TestOutputIsReproducible(t *testing.T) {
	dir := t.TempDir()
	copyFile(t, testutil.ResourcePath(t, "pattern.png"), dir, "pattern.png")
	const doc = `<body>a<img src=pattern.png>`
	env := []string{"SOURCE_DATE_EPOCH=0"}
	first := runIn(t, dir, env, doc, "-", "-")
	second := runIn(t, dir, env, doc, "-", "-")
	if first.exit != 0 || second.exit != 0 {
		t.Fatalf("exit %d and %d", first.exit, second.exit)
	}
	if !bytes.Equal(first.stdout, second.stdout) {
		t.Error("two runs wrote different files")
	}
}

func TestNoHTTPRedirectsOption(t *testing.T) {
	root := testutil.HTTPServer(t)
	if res := runCmd(t, "", "--allow-private-networks", "--no-http-redirects", root+"/gzip", "-"); res.exit != 0 || len(res.stderr) != 0 {
		t.Errorf("a page without redirect: exit %d, stderr %q", res.exit, res.stderr)
	}
	for _, path := range []string{"/bad", "/redirect"} {
		res := runCmd(t, "", "--allow-private-networks", "--no-http-redirects", root+path, "-")
		if res.exit != 1 || !bytes.HasPrefix(res.stderr, []byte("pdfgen: ")) {
			t.Errorf("%s: exit %d, stderr %q", path, res.exit, res.stderr)
		}
	}
	res := runCmd(t, `<link rel=stylesheet href="`+root+`/redirect">`, "--allow-private-networks", "--no-http-redirects", "-", "-")
	if lines := stderrLines(res); res.exit != 0 || len(lines) != 1 || !strings.Contains(lines[0], "Failed to load stylesheet") {
		t.Errorf("a redirected stylesheet: exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestFailOnHTTPErrorsOption(t *testing.T) {
	root := testutil.HTTPServer(t)
	for _, path := range []string{"/gzip", "/redirect"} {
		if res := runCmd(t, "", "--allow-private-networks", "--fail-on-http-errors", root+path, "-"); res.exit != 0 || len(res.stderr) != 0 {
			t.Errorf("%s: exit %d, stderr %q", path, res.exit, res.stderr)
		}
	}
	res := runCmd(t, "", "--allow-private-networks", "--fail-on-http-errors", root+"/bad", "-")
	if res.exit != 1 || !bytes.HasPrefix(res.stderr, []byte("pdfgen: ")) {
		t.Errorf("/bad: exit %d, stderr %q", res.exit, res.stderr)
	}
	res = runCmd(t, `<link rel=stylesheet href="`+root+`/bad">`, "--allow-private-networks", "--fail-on-http-errors", "-", "-")
	if res.exit != 1 || bytes.Contains(res.stderr, []byte("ERROR:")) {
		t.Errorf("a stylesheet that fails: exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestNoRedirectsAndFailOnErrors(t *testing.T) {
	root := testutil.HTTPServer(t)
	flags := []string{"--no-http-redirects", "--fail-on-http-errors"}
	if res := runCmd(t, "", append([]string{"--allow-private-networks"}, append(flags, root+"/gzip", "-")...)...); res.exit != 0 || len(res.stderr) != 0 {
		t.Errorf("/gzip: exit %d, stderr %q", res.exit, res.stderr)
	}
	for _, path := range []string{"/redirect", "/bad"} {
		if res := runCmd(t, "", append([]string{"--allow-private-networks"}, append(flags, root+path, "-")...)...); res.exit != 1 {
			t.Errorf("%s: exit %d, stderr %q", path, res.exit, res.stderr)
		}
	}
	res := runCmd(t, `<link rel=stylesheet href="`+root+`/bad">`, append([]string{"--allow-private-networks"}, append(flags, "-", "-")...)...)
	if res.exit != 1 {
		t.Errorf("a stylesheet that fails: exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestHTTPHeaderOption(t *testing.T) {
	root := testutil.HTTPServer(t)
	tests := [][]string{
		{"/gzip"},
		{"/auth", "--http-header", "Authorization:auth"},
		{"/auth", "--http-header", "test:test", "--http-header", "Authorization:auth"},
	}
	for _, tt := range tests {
		args := append([]string{root + tt[0], "-"}, tt[1:]...)
		if res := runCmd(t, "", append([]string{"--allow-private-networks"}, args...)...); res.exit != 0 || len(res.stderr) != 0 {
			t.Errorf("%v: exit %d, stderr %q", tt, res.exit, res.stderr)
		}
	}
}

func TestHTTPHeaderOptionWithoutAuthorization(t *testing.T) {
	root := testutil.HTTPServer(t)
	tests := [][]string{
		{"/auth"},
		{"/auth", "--http-header", "Authorization:bad"},
		{"/auth", "--http-header", "test:auth"},
	}
	for _, tt := range tests {
		args := append([]string{root + tt[0], "-"}, tt[1:]...)
		if res := runCmd(t, "", append([]string{"--allow-private-networks"}, args...)...); res.exit != 1 || !bytes.HasPrefix(res.stderr, []byte("pdfgen: ")) {
			t.Errorf("%v: exit %d, stderr %q", tt, res.exit, res.stderr)
		}
	}
}

func TestAllowedProtocolsOption(t *testing.T) {
	doc := `<img src="` + testutil.ResourceURL(t, "pattern.png") + `">`
	for _, args := range [][]string{
		{"-", "-"},
		{"--allowed-protocols", "file", "-", "-"},
		{"--allowed-protocols", "file,http", "-", "-"},
		{"--allowed-protocols", "file,file", "-", "-"},
		{"--allowed-protocols", "Http,File", "-", "-"},
	} {
		if res := runCmd(t, doc, append([]string{"--allow-private-networks"}, args...)...); res.exit != 0 || len(res.stderr) != 0 {
			t.Errorf("%v: exit %d, stderr %q", args, res.exit, res.stderr)
		}
	}
}

func TestAllowedProtocolsWithData(t *testing.T) {
	data, err := os.ReadFile(testutil.ResourcePath(t, "pattern.png"))
	if err != nil {
		t.Fatal(err)
	}
	doc := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(data) + `">`
	for _, args := range [][]string{
		{"-", "-"},
		{"--allowed-protocols", "data", "-", "-"},
		{"--allowed-protocols", "File,Data", "-", "-"},
	} {
		if res := runCmd(t, doc, append([]string{"--allow-private-networks"}, args...)...); res.exit != 0 || len(res.stderr) != 0 {
			t.Errorf("%v: exit %d, stderr %q", args, res.exit, res.stderr)
		}
	}
}

func TestDisallowedProtocols(t *testing.T) {
	doc := `<img src="` + testutil.ResourceURL(t, "pattern.png") + `">`
	for _, protocols := range []string{"http", "http,https", "filetest", ""} {
		res := runCmd(t, doc, "--allow-private-networks", "--allowed-protocols", protocols, "-", "-")
		lines := stderrLines(res)
		if res.exit != 0 || len(lines) != 1 || !strings.Contains(lines[0], "URI uses disallowed protocol") {
			t.Errorf("--allowed-protocols %q: exit %d, stderr %q", protocols, res.exit, res.stderr)
		}
	}
}

func TestRedirectLoopFails(t *testing.T) {
	root := testutil.HTTPServer(t)
	res := runCmd(t, "", "--allow-private-networks", root+"/redirect-loop", "-")
	if res.exit != 1 || !bytes.Contains(res.stderr, []byte("infinite loop")) {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
}
