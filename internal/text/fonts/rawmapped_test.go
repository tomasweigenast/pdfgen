package fonts

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
)

func TestRawIsMappedMatchesMapping(t *testing.T) {
	raw := readResource(t, "testfont.otf")
	p := filepath.Join(t.TempDir(), "testfont.otf")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	fc := &FontConfiguration{
		files:     make(map[string]fontData),
		systemSet: make(map[fontscan.Location]*Face),
	}
	f, err := fc.loadSystem(fontscan.Location{File: p})
	if err != nil {
		t.Fatal(err)
	}
	wantMapped := false
	switch runtime.GOOS {
	case "darwin", "linux", "freebsd", "netbsd", "openbsd", "dragonfly", "android", "ios":
		wantMapped = true
	}
	if got := f.RawIsMapped(); got != wantMapped {
		t.Errorf("system font RawIsMapped() = %v, want %v on %s", got, wantMapped, runtime.GOOS)
	}
	copied, err := NewFace(raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	if copied.RawIsMapped() {
		t.Error("NewFace over heap bytes reports a mapping")
	}
}
