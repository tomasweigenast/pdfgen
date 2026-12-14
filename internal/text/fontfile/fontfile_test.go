package fontfile

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// sfnt builds a minimal font table directory holding the given tables. base
// is the absolute offset the directory will sit at inside the file.
func sfnt(base int, tables map[string][]byte, order []string) []byte {
	head := 12 + 16*len(order)
	out := make([]byte, head)
	binary.BigEndian.PutUint32(out[0:], 0x00010000)
	binary.BigEndian.PutUint16(out[4:], uint16(len(order)))
	for i, tag := range order {
		rec := out[12+16*i:]
		copy(rec[0:4], tag)
		binary.BigEndian.PutUint32(rec[8:], uint32(base+len(out)))
		binary.BigEndian.PutUint32(rec[12:], uint32(len(tables[tag])))
		out = append(out, tables[tag]...)
	}
	return out
}

func writeFile(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "font.bin")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOpenReadTable(t *testing.T) {
	data := sfnt(0, map[string][]byte{"head": []byte("HEAD"), "cmap": []byte("cmapdata")}, []string{"cmap", "head"})
	p := writeFile(t, data)
	f, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Release()
	if string(f.Bytes()) != string(data) {
		t.Fatal("bytes differ")
	}
	if f.NumFaces() != 1 {
		t.Fatalf("NumFaces = %d", f.NumFaces())
	}
	if got := string(f.Table(0, "cmap")); got != "cmapdata" {
		t.Fatalf("cmap = %q", got)
	}
	if f.Table(0, "glyf") != nil || f.Table(1, "head") != nil {
		t.Fatal("missing table or face must be nil")
	}
}

func TestShareAndRelease(t *testing.T) {
	p := writeFile(t, sfnt(0, map[string][]byte{"head": []byte("x")}, []string{"head"}))
	a, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("same file must share one mapping")
	}
	c := a.Retain()
	a.Release()
	b.Release()
	if len(c.Bytes()) == 0 {
		t.Fatal("still retained")
	}
	c.Release()
	mustPanic(t, func() { c.Bytes() })
	mustPanic(t, func() { c.Release() })
	d, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if d == a {
		t.Fatal("released file must not be reused")
	}
	d.Release()
}

func mustPanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	fn()
}

func TestMissingFile(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "nope.ttf")); err == nil {
		t.Fatal("expected error")
	}
}

func TestGarbageAndTruncated(t *testing.T) {
	full := sfnt(0, map[string][]byte{"head": []byte("HEADHEAD")}, []string{"head"})
	ttc := make([]byte, 12)
	copy(ttc, "ttcf")
	binary.BigEndian.PutUint32(ttc[8:], 0xFFFFFFFF)
	for _, data := range [][]byte{nil, {1, 2, 3}, full[:14], full[:len(full)-3], ttc, []byte("garbage garbage garbage garbage")} {
		p := writeFile(t, data)
		f, err := Open(p)
		if err != nil {
			t.Fatal(err)
		}
		_ = f.NumFaces()
		for i := -1; i < 3; i++ {
			_ = f.Table(i, "head")
		}
		f.Release()
	}
}

func TestTTC(t *testing.T) {
	hdr := 12 + 8
	f0 := sfnt(hdr, map[string][]byte{"name": []byte("zero")}, []string{"name"})
	f1 := sfnt(hdr+len(f0), map[string][]byte{"name": []byte("one!")}, []string{"name"})
	data := make([]byte, hdr)
	copy(data, "ttcf")
	binary.BigEndian.PutUint32(data[4:], 0x00010000)
	binary.BigEndian.PutUint32(data[8:], 2)
	binary.BigEndian.PutUint32(data[12:], uint32(hdr))
	binary.BigEndian.PutUint32(data[16:], uint32(hdr+len(f0)))
	data = append(append(data, f0...), f1...)
	f, err := Open(writeFile(t, data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Release()
	if f.NumFaces() != 2 {
		t.Fatalf("NumFaces = %d", f.NumFaces())
	}
	if off, ok := f.FaceOffset(1); !ok || off != uint32(hdr+len(f0)) {
		t.Fatalf("FaceOffset(1) = %d %v", off, ok)
	}
	if string(f.Table(0, "name")) != "zero" || string(f.Table(1, "name")) != "one!" {
		t.Fatal("wrong face tables")
	}
}

func TestConcurrentOpenRelease(t *testing.T) {
	p := writeFile(t, sfnt(0, map[string][]byte{"head": []byte("concurrent")}, []string{"head"}))
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				f, err := Open(p)
				if err != nil {
					t.Error(err)
					return
				}
				if string(f.Table(0, "head")) != "concurrent" {
					t.Error("bad table")
				}
				f.Release()
			}
		}()
	}
	wg.Wait()
}

var largeFonts = []string{
	"/System/Library/Fonts/PingFang.ttc",
	"/System/Library/Fonts/Apple Color Emoji.ttc",
	"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
	"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
	`C:\Windows\Fonts\msyh.ttc`,
}

func largeFont(b *testing.B) string {
	for _, p := range largeFonts {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	b.Skip("no large font found")
	return ""
}

func BenchmarkOpen(b *testing.B) {
	p := largeFont(b)
	b.ReportAllocs()
	for b.Loop() {
		f, err := Open(p)
		if err != nil {
			b.Fatal(err)
		}
		_ = f.Table(0, "cmap")
		f.Release()
	}
}

func BenchmarkReadFile(b *testing.B) {
	p := largeFont(b)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := os.ReadFile(p); err != nil {
			b.Fatal(err)
		}
	}
}
