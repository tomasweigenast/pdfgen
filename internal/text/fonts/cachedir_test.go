package fonts

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The index of system fonts is built once per process, so the cache
// directory tests run in a child process of their own.
const cacheDirChild = "PDFGEN_FONTS_CACHE_DIR_CHILD"

// TestUnwritableCacheDirKeepsSystemFonts checks that a cache directory that
// cannot be created only costs the cache: the installed fonts are still
// indexed.
func TestUnwritableCacheDirKeepsSystemFonts(t *testing.T) {
	if dir := os.Getenv(cacheDirChild); dir != "" {
		if NewFontConfiguration(WithCacheDir(dir)).system() == nil {
			t.Fatal("no system fonts with an unwritable cache directory")
		}
		return
	}
	if NewFontConfiguration().system() == nil {
		t.Skip("no system fonts")
	}
	// A directory inside a regular file can be created on no platform.
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestUnwritableCacheDirKeepsSystemFonts$", "-test.count=1")
	cmd.Env = append(os.Environ(), cacheDirChild+"="+filepath.Join(file, "cache"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v\n%s", err, out)
	}
}
