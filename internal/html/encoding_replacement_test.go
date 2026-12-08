package html

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// Labels of the "replacement" encoding (WHATWG Encoding §4.2) decode a whole
// document as one U+FFFD. They are skipped like unknown labels, with a
// warning, so that the text survives.
func TestReplacementLabelsAreSkipped(t *testing.T) {
	for _, tt := range []struct {
		data                string
		override, transport string
		want                string
	}{
		{"<meta charset=iso-2022-kr><p>caf\xe9", "", "", "windows-1252"},
		{"<p>caf\xe9", "hz-gb-2312", "", "windows-1252"},
		{"<p>caf\xe9", "", "csiso2022kr", "windows-1252"},
		{"<p>caf\xc3\xa9", "iso-2022-cn", "utf-8", "utf-8"},
		{"<meta charset=utf-8><p>caf\xc3\xa9", "", "iso-2022-cn-ext", "utf-8"},
		// An escaped label is not hidden, but still never wins.
		{"<meta charset=\"iso&#x2d;2022-kr\"><p>caf\xe9", "", "", "windows-1252"},
		// A skipped meta lets a later one decide.
		{"<meta charset=iso-2022-kr><meta charset=utf-8><p>caf\xc3\xa9", "", "", "utf-8"},
		{"<meta charset=ISO-2022-KR><meta charset=iso-8859-2><p>caf\xe9", "", "", "iso-8859-2"},
	} {
		logs := testutil.CaptureLogs(t)
		doc, err := Parse(bytes.NewReader([]byte(tt.data)), tt.override, "", WithTransportEncoding(tt.transport))
		if err != nil {
			t.Fatal(err)
		}
		if doc.Encoding != tt.want {
			t.Errorf("%q: encoding %s, want %s", tt.data, doc.Encoding, tt.want)
		}
		if got := find(t, doc, "p").ChildText(); got != "café" {
			t.Errorf("%q: text %q", tt.data, got)
		}
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "replacement") {
			t.Errorf("%q: warnings %q", tt.data, w)
		}
		logs.Close()
	}
}

// A meta naming the replacement encoding is detected as if its label were
// unknown.
func TestReplacementMetaActsAsUnknownLabel(t *testing.T) {
	for _, rest := range []string{"<p>caf\xc3\xa9", "<p>caf\xe9", "<meta charset=koi8-r><p>\xc1", "<meta http-equiv=content-type content='text/html; charset=utf-8'>\xc3\xa9"} {
		testutil.CaptureLogs(t)
		_, got, _ := DetectEncoding([]byte("<meta charset=Iso-2022-Kr>"+rest), "", "")
		_, want, _ := DetectEncoding([]byte("<meta charset=bogus-2022>"+rest), "", "")
		if got != want {
			t.Errorf("%q: %s, want %s", rest, got, want)
		}
	}
}
