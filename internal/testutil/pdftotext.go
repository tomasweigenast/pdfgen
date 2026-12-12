package testutil

import (
	"os/exec"
	"strings"
	"testing"
)

// PopplerPdftotext returns the path of a Poppler pdftotext, or skips the
// test. Other extractors, such as Xpdf's, ignore an empty ActualText and so
// extract text the PDF hides on purpose.
func PopplerPdftotext(t testing.TB) string {
	t.Helper()
	path, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not found in PATH")
	}
	out, _ := exec.Command(path, "-v").CombinedOutput()
	if !strings.Contains(strings.ToLower(string(out)), "poppler") {
		t.Skip("pdftotext is not Poppler's, which honors an empty ActualText")
	}
	return path
}
