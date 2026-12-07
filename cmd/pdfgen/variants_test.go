package main

import (
	"bytes"
	"testing"
)

func runVariant(t *testing.T, stdin string, args ...string) []byte {
	t.Helper()
	res := runCmd(t, stdin, append(args, "-", "-")...)
	if res.exit != 0 {
		t.Fatalf("exit status = %d: %s", res.exit, res.stderr)
	}
	if len(res.stderr) != 0 {
		t.Errorf("stderr = %q, want nothing", res.stderr)
	}
	return res.stdout
}

func assertHas(t *testing.T, out []byte, want ...string) {
	t.Helper()
	for _, w := range want {
		if !bytes.Contains(out, []byte(w)) {
			t.Errorf("PDF has no %q", w)
		}
	}
}

var pdfaVersions = []struct{ version, pdfVersion string }{
	{"1a", "1.4"},
	{"2b", "1.7"},
	{"3u", "1.7"},
	{"4e", "2.0"},
}

func TestPDFAVariants(t *testing.T) {
	for _, tt := range pdfaVersions {
		t.Run(tt.version, func(t *testing.T) {
			out := runVariant(t, `<html lang=en>test`, "--pdf-variant=pdf/a-"+tt.version, "--uncompressed-pdf")
			assertHas(t, out, "PDF-"+tt.pdfVersion, `part="`+tt.version[:1]+`"`)
		})
	}
}

func TestCompressedPDFAVariants(t *testing.T) {
	for _, tt := range pdfaVersions {
		t.Run(tt.version, func(t *testing.T) {
			out := runVariant(t, `<html lang=en>test`, "--pdf-variant=pdf/a-"+tt.version)
			assertHas(t, out, "PDF-"+tt.pdfVersion)
		})
	}
}

func TestPDFA1bHasCIDSet(t *testing.T) {
	res := runCmd(t, `test`, "--pdf-variant=pdf/a-1b", "--uncompressed-pdf", "-", "-")
	if res.exit != 0 {
		t.Fatalf("exit status = %d: %s", res.exit, res.stderr)
	}
	assertHas(t, res.stdout, "PDF-1.4", "CIDSet")
}

var pdfuaVersions = []struct{ version, pdfVersion string }{
	{"1", "1.7"},
	{"2", "2.0"},
}

func TestPDFUAVariants(t *testing.T) {
	for _, tt := range pdfuaVersions {
		t.Run(tt.version, func(t *testing.T) {
			out := runVariant(t, `<html lang=en>test`, "--pdf-variant=pdf/ua-"+tt.version, "--uncompressed-pdf")
			assertHas(t, out, "PDF-"+tt.pdfVersion, `part="`+tt.version+`"`)
		})
	}
}

func TestCompressedPDFUAVariants(t *testing.T) {
	for _, tt := range pdfuaVersions {
		t.Run(tt.version, func(t *testing.T) {
			out := runVariant(t, `<html lang=en>test`, "--pdf-variant=pdf/ua-"+tt.version)
			assertHas(t, out, "PDF-"+tt.pdfVersion)
		})
	}
}

func TestPDFVariantFlagKeepsAGivenVersion(t *testing.T) {
	out := runVariant(t, `<html lang=en>test`, "--pdf-variant=pdf/a-3b", "--pdf-version=2.0", "--uncompressed-pdf")
	assertHas(t, out, "PDF-2.0", `pdfaid:part="3"`)
}
