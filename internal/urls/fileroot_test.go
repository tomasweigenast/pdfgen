package urls

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// With a file root, only files inside it are read: not files elsewhere,
// not through ../, and not through a symbolic link that leaves it.
func TestFetchFileRoot(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	outside := filepath.Join(dir, "secret.txt")
	for path, data := range map[string]string{filepath.Join(root, "a", "in.css"): "in", outside: "secret"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip(err)
	}
	f := NewDefaultFetcher()
	f.fileRoot = root
	for path, ok := range map[string]bool{
		filepath.Join(root, "a", "in.css"): true,
		outside:                            false,
		filepath.Join(root, "a", "..", "..", "secret.txt"): false,
		link:                        false,
		root + "x/../../secret.txt": false,
	} {
		u := PathToURL(path)
		if path == root+"x/../../secret.txt" {
			u = "file://" + filepath.ToSlash(path)
		}
		resp, err := f.Fetch(context.Background(), u, nil)
		if err == nil {
			resp.Body.Close()
		}
		if (err == nil) != ok {
			t.Errorf("%s: err = %v, want served = %t", u, err, ok)
		}
	}
}
