package fontfile

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestOpenRejectsNonRegularFiles checks that directories and devices are
// never read or mapped: a device such as /dev/zero has no end, and mapping
// one could expose memory that is not a file.
func TestOpenRejectsNonRegularFiles(t *testing.T) {
	paths := []string{t.TempDir()}
	if runtime.GOOS != "windows" {
		paths = append(paths, "/dev/null", "/dev/zero")
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		f, err := Open(p)
		if err == nil {
			f.Release()
			t.Errorf("Open(%s) succeeded", p)
		}
	}
}

// TestReplacedFileKeepsTheOldMapping checks that a font file replaced on
// disk (written to a new file and renamed over the old one, as package
// managers do) leaves the bytes of an open File unchanged, and that a new
// Open gives the new revision.
func TestReplacedFileKeepsTheOldMapping(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("an open file cannot be replaced on Windows")
	}
	a := sfnt(0, map[string][]byte{"head": []byte("first")}, []string{"head"})
	b := sfnt(0, map[string][]byte{"head": []byte("second revision")}, []string{"head"})
	p := writeFile(t, a)
	old, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Release()

	next := filepath.Join(filepath.Dir(p), "next.bin")
	if err := os.WriteFile(next, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, p); err != nil {
		t.Fatal(err)
	}
	if string(old.Bytes()) != string(a) || string(old.Table(0, "head")) != "first" {
		t.Fatal("the open file changed with the file on disk")
	}
	cur, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer cur.Release()
	if cur == old {
		t.Fatal("a replaced file shares the old mapping")
	}
	if string(cur.Table(0, "head")) != "second revision" {
		t.Fatalf("head = %q", cur.Table(0, "head"))
	}
}
