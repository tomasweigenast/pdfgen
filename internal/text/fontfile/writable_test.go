//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package fontfile

import (
	"os"
	"testing"
)

// A file that the process itself, or anyone but its owner, may write is read
// into memory instead of being mapped: truncating a mapped file would crash
// the process with SIGBUS.
func TestWritableFilesAreNotMapped(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root owns the test files")
	}
	mapWritable.Store(false)
	defer mapWritable.Store(true)
	data := sfnt(0, map[string][]byte{"head": []byte("writable")}, []string{"head"})
	for _, mode := range []os.FileMode{0o644, 0o444, 0o666} {
		p := writeFile(t, data)
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
		f, err := Open(p)
		if err != nil {
			t.Fatal(err)
		}
		if f.Mapped() {
			t.Errorf("a file of the process with mode %v is mapped", mode)
		}
		f.Release()
	}
}

func TestSafeToMap(t *testing.T) {
	for _, tt := range []struct {
		uid, euid int
		mode      os.FileMode
		want      bool
	}{
		{0, 1000, 0o644, true},
		{0, 0, 0o644, true},
		{1000, 1000, 0o444, false},
		{1001, 1000, 0o644, true},
		{0, 1000, 0o664, false},
		{0, 1000, 0o646, false},
	} {
		if got := safeToMap(tt.mode, tt.uid, tt.euid); got != tt.want {
			t.Errorf("safeToMap(%v, uid %d, euid %d) = %t, want %t", tt.mode, tt.uid, tt.euid, got, tt.want)
		}
	}
}
