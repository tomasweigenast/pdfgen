package fontfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenRegularRejectsOtherFilesBeforeOpening(t *testing.T) {
	dir := t.TempDir()
	if f, err := openRegular(dir); err == nil {
		f.Close()
		t.Error("a directory must be rejected")
	}
	if _, err := openRegular(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Errorf("missing file: %v", err)
	}
	p := filepath.Join(dir, "font")
	if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := openRegular(p)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}
