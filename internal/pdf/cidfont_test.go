package pdf_test

import (
	"bytes"
	"encoding/binary"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// cidFontsDir returns a base URL in the directory of cid.otf, a CID-keyed CFF
// font whose CIDs are not its glyph indices, and named.otf, a name-keyed font
// with the same outlines, metrics and characters.
func cidFontsDir(t *testing.T) string {
	return testutil.ResourceURL(t, "../../internal/pdf/fonts/subset/testdata/page.html")
}

const cidText = "abcd汉字e"

func cidFontPage(family string) string {
	return `<meta charset="utf-8"><style>
		@page { size: 300px 80px; margin: 0 }
		@font-face { font-family: cid; src: url(cid.otf) }
		@font-face { font-family: named; src: url(named.otf) }
		body { font-family: ` + family + `; font-size: 60px; line-height: 80px }
	</style>` + cidText
}

func TestCIDKeyedFontDrawsItsGlyphs(t *testing.T) {
	testutil.AssertNoLogs(t)
	render := func(family string, opts pdf.Options) []byte {
		t.Helper()
		out := writePDF(t, cidFontPage(family), opts, boxtest.WithBaseURL(cidFontsDir(t)))
		return testutil.WritePNG(t, out, testutil.PixelZoom)
	}
	want := render("named", pdf.Options{})
	if got := render("named", pdf.Options{}); !bytes.Equal(got, want) {
		t.Fatal("the rendering is not reproducible")
	}
	for name, opts := range map[string]pdf.Options{
		"subset":         {},
		"subset hinting": {Hinting: true},
		"full font":      {FullFonts: true},
	} {
		if !bytes.Equal(render("cid", opts), want) {
			t.Errorf("%s: the CID-keyed font draws other glyphs than the name-keyed one", name)
		}
	}
}

func TestMalformedCIDKeyedFontIsEmbeddedWholeWithItsCIDs(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(testutil.ModuleRoot(t), "internal", "pdf", "fonts", "subset", "testdata", "cid.otf"))
	if err != nil {
		t.Fatal(err)
	}
	// A maxp table with one glyph less than the CFF table cannot be subset;
	// the last glyph is not used.
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := 0; i < n; i++ {
		rec := data[12+16*i:]
		if string(rec[:4]) == "maxp" {
			at := int(binary.BigEndian.Uint32(rec[8:]))
			binary.BigEndian.PutUint16(data[at+4:], 7)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cid.otf"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"named.otf"} {
		b, err := os.ReadFile(filepath.Join(testutil.ModuleRoot(t), "internal", "pdf", "fonts", "subset", "testdata", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := boxtest.WithBaseURL((&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(dir), "/") + "/"}).String())
	page := func(family string) string {
		return strings.Replace(cidFontPage(family), cidText, "abcd\u6c49\u5b57", 1)
	}
	logs := testutil.CaptureLogs(t)
	got := testutil.WritePNG(t, writePDF(t, page("cid"), pdf.Options{}, base), testutil.PixelZoom)
	if lines := logs.Lines(); len(lines) != 1 || !strings.Contains(lines[0], "embedding the whole font") {
		t.Errorf("logs = %q, want the whole font warning", lines)
	}
	want := testutil.WritePNG(t, writePDF(t, page("named"), pdf.Options{}, base), testutil.PixelZoom)
	if !bytes.Equal(got, want) {
		t.Error("the whole CID-keyed font draws other glyphs than the name-keyed one")
	}
}

func TestCIDKeyedFontTextIsCopied(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writePDF(t, cidFontPage("cid"), pdf.Options{}, boxtest.WithBaseURL(cidFontsDir(t)))
	if !bytes.Contains(out, []byte("/Subtype /CIDFontType0")) || !bytes.Contains(out, []byte("/Subtype /OpenType")) {
		t.Fatal("the font is not embedded as an OpenType CIDFontType0 font")
	}
	// The codes shown are the CIDs of the subset, 1 to 7 in drawing order,
	// and the ToUnicode map sends them back to the text.
	pairs := regexp.MustCompile(`<([0-9a-f]{4})> <([0-9a-f]+)>`).FindAllSubmatch(out, -1)
	got := map[string]string{}
	for _, p := range pairs {
		got[string(p[1])] = string(p[2])
	}
	want := map[string]string{
		"0001": "0061", "0002": "0062", "0003": "0063", "0004": "0064",
		"0005": "6c49", "0006": "5b57", "0007": "0065",
	}
	for cid, text := range want {
		if got[cid] != text {
			t.Errorf("ToUnicode of CID %s = %q, want %q", cid, got[cid], text)
		}
	}

	path, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not found in PATH")
	}
	file := filepath.Join(t.TempDir(), "cid.pdf")
	if err := os.WriteFile(file, out, 0o600); err != nil {
		t.Fatal(err)
	}
	// Some builds, such as the Windows ones, default to Latin-1 and drop
	// the CJK characters.
	text, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
	if err != nil {
		t.Fatalf("pdftotext: %v\n%s", err, text)
	}
	if got := strings.TrimSpace(string(text)); got != cidText {
		t.Errorf("extracted text = %q, want %q", got, cidText)
	}
}

func TestCIDKeyedSystemFontSubsetDrawsLikeTheWholeFont(t *testing.T) {
	const font = "/System/Library/Fonts/Hiragino Sans GB.ttc"
	if _, err := os.Stat(font); err != nil {
		t.Skip("no CID-keyed system font")
	}
	testutil.AssertNoLogs(t)
	source := `<meta charset="utf-8"><style>
		@page { size: 200px 40px; margin: 0 }
		@font-face { font-family: cjk; src: url("file://` + font + `") }
		body { font-family: cjk; font-size: 20px; line-height: 40px }
	</style>汉字测试 abc 中文`
	render := func(opts pdf.Options) ([]byte, int) {
		t.Helper()
		out := writePDF(t, source, opts)
		return testutil.WritePNG(t, out, testutil.PixelZoom), len(out)
	}
	whole, wholeSize := render(pdf.Options{FullFonts: true})
	subset, subsetSize := render(pdf.Options{})
	if !bytes.Equal(subset, whole) {
		t.Error("the subset draws other glyphs than the whole font")
	}
	if subsetSize*100 > wholeSize {
		t.Errorf("file of %d bytes with the subset, %d with the whole font", subsetSize, wholeSize)
	}
}
