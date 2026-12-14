package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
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

func TestShaperFlag(t *testing.T) {
	for _, v := range []string{"auto", "gotext"} {
		res := runCmd(t, `<p>hello`, "--shaper="+v, "-", "-")
		if res.exit != 0 {
			t.Errorf("--shaper=%s: exit status = %d: %s", v, res.exit, res.stderr)
		}
	}
	res := runCmd(t, `<p>hello`, "--shaper", "harfbuzz", "-", "-")
	if harfbuzz.Available() {
		if res.exit != 0 {
			t.Errorf("--shaper harfbuzz: exit status = %d: %s", res.exit, res.stderr)
		}
	} else if res.exit == 0 || !strings.Contains(string(res.stderr), "cgo") {
		t.Errorf("--shaper harfbuzz without cgo: exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestShaperFlagInvalid(t *testing.T) {
	res := runCmd(t, `<p>hello`, "--shaper=icu", "-", "-")
	if res.exit != 2 || !strings.Contains(string(res.stderr), "--shaper") || !strings.Contains(string(res.stderr), "'auto', 'harfbuzz', 'gotext'") {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestShaperInHelp(t *testing.T) {
	res := runCmd(t, ``, "--help")
	if !strings.Contains(string(res.stdout), "--shaper") {
		t.Error("the help does not list --shaper")
	}
}
