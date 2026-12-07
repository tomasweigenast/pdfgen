package pdfgen_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestMalformedURLLink(t *testing.T) {
	tests := []struct{ url, base string }{
		{"https://example.org]", testutil.ResourceURL(t, "<test>")},
		{"https://example.org]", "https://example.org]"},
		{"https://example.org/", "https://example.org]"},
	}
	for _, tt := range tests {
		t.Run(tt.url+" "+tt.base, func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			h := fakeHTML(t, `<p><a href="`+tt.url+`">My Link</a></p>`, pdfgen.WithBaseURL(tt.base))
			pdf := string(writeFakePDF(t, h, pdfgen.Options{}))

			lines := logs.Lines()
			if len(lines) != 1 || !strings.Contains(lines[0], "Malformed") || !strings.Contains(lines[0], "]") {
				t.Errorf("logs: %q", lines)
			}
			uris := regexp.MustCompile(`/URI \((.*)\)`).FindAllStringSubmatch(pdf, -1)
			types := regexp.MustCompile(`/S (/\w*)`).FindAllStringSubmatch(pdf, -1)
			subtypes := regexp.MustCompile(`/Subtype (/\w*)`).FindAllStringSubmatch(pdf, -1)
			if len(uris) == 0 || uris[0][1] != tt.url {
				t.Errorf("/URI = %q, want %q", uris, tt.url)
			}
			if len(subtypes) == 0 || subtypes[0][1] != "/Link" {
				t.Errorf("/Subtype = %q, want /Link", subtypes)
			}
			if len(types) == 0 || types[0][1] != "/URI" {
				t.Errorf("/S = %q, want /URI", types)
			}
		})
	}
}

func TestBaseURLInVariable(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := fakeHTML(t, `<p style="--b: url(pattern.png); background-image: var(--b)">`,
		pdfgen.WithBaseURL(testutil.ResourceURL(t, "<test>")))
	out := writeFakePDF(t, h, pdfgen.Options{})
	if !strings.Contains(string(out), "/Subtype /Image") {
		t.Error("the background image was not drawn")
	}
}
