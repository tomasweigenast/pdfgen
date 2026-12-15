package fontfile

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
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

func TestReleasedFileIsHarmlessInProduction(t *testing.T) {
	old := strict
	strict = false
	defer func() { strict = old }()
	f, err := Open(writeFile(t, sfnt(0, map[string][]byte{"head": []byte("x")}, []string{"head"})))
	if err != nil {
		t.Fatal(err)
	}
	f.Release()
	if f.Bytes() != nil || f.Table(0, "head") != nil || f.NumFaces() != 0 {
		t.Fatal("released file must return no bytes")
	}
	f.Release()
	if f.Retain() != f || f.Bytes() != nil {
		t.Fatal("Retain of a released file must not resurrect it")
	}
}

func TestFaceOffsetInsideFile(t *testing.T) {
	hdr := 12 + 8
	f0 := sfnt(hdr, map[string][]byte{"name": []byte("zero")}, []string{"name"})
	data := make([]byte, hdr)
	copy(data, "ttcf")
	binary.BigEndian.PutUint32(data[8:], 2)
	binary.BigEndian.PutUint32(data[12:], uint32(hdr))
	data = append(data, f0...)
	for _, bad := range []uint32{uint32(len(data)), uint32(len(data)) - 11, 0xFFFFFFF0} {
		binary.BigEndian.PutUint32(data[16:], bad)
		f, err := Open(writeFile(t, data))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := f.FaceOffset(1); ok {
			t.Errorf("offset %d outside the file accepted", bad)
		}
		if f.Table(1, "name") != nil {
			t.Errorf("table of offset %d found", bad)
		}
		if _, ok := f.FaceOffset(0); !ok {
			t.Error("valid face rejected")
		}
		f.Release()
	}
}

func TestNumFacesRecognizesSfnt(t *testing.T) {
	for _, tc := range []struct {
		magic string
		want  int
	}{
		{"\x00\x01\x00\x00", 1}, {"OTTO", 1}, {"true", 1}, {"typ1", 1},
		{"wOFF", 0}, {"<htm", 0}, {"\x00\x00\x00\x00", 0}, {"%PDF", 0},
	} {
		data := append([]byte(tc.magic), make([]byte, 40)...)
		f, err := Open(writeFile(t, data))
		if err != nil {
			t.Fatal(err)
		}
		if got := f.NumFaces(); got != tc.want {
			t.Errorf("NumFaces(%q) = %d, want %d", tc.magic, got, tc.want)
		}
		if _, ok := f.FaceOffset(0); ok != (tc.want == 1) {
			t.Errorf("FaceOffset(%q) ok = %v", tc.magic, ok)
		}
		f.Release()
	}
}

func TestOpenDescribesOneRevision(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("an open file cannot be replaced on Windows")
	}
	a := sfnt(0, map[string][]byte{"head": []byte("first")}, []string{"head"})
	b := sfnt(0, map[string][]byte{"head": []byte("second revision")}, []string{"head"})
	p := writeFile(t, a)
	other := writeFile(t, b)
	afterStat = func() {
		if err := os.Rename(other, p); err != nil {
			t.Error(err)
		}
	}
	defer func() { afterStat = nil }()
	f, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Release()
	if int64(len(f.Bytes())) != f.key.size {
		t.Fatalf("key size %d, mapped %d bytes", f.key.size, len(f.Bytes()))
	}
	if string(f.Bytes()) != string(a) {
		t.Fatal("bytes come from a different revision than the key")
	}
}

func TestReadCopyIsPrivateAndSized(t *testing.T) {
	p := writeFile(t, []byte("0123456789"))
	fd, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	data, err := readCopy(fd, 4) // the file is longer than the stated size
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "0123" {
		t.Fatalf("readCopy = %q, want the stated 4 bytes", data)
	}
	data[0] = 'X'
	if disk, _ := os.ReadFile(p); string(disk) != "0123456789" {
		t.Fatal("writing to the copy changed the file")
	}
	if _, err := readCopy(fd, 11); err == nil {
		t.Fatal("a short file must be an error")
	}
}

func TestBytesAreReadOnly(t *testing.T) {
	data := sfnt(0, map[string][]byte{"head": []byte("readonly")}, []string{"head"})
	p := writeFile(t, data)
	f, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Release()
	if runtime.GOOS == "windows" && f.Mapped() {
		t.Fatal("Windows must read a private copy")
	}
	if len(f.Bytes()) != len(data) {
		t.Fatalf("Open returned %d bytes, want %d", len(f.Bytes()), len(data))
	}
	if f.Mapped() {
		return // PROT_READ: a write would fault; nothing to mutate safely
	}
	f.Bytes()[len(data)-1] ^= 0xFF
	disk, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(disk) != string(data) {
		t.Fatal("writing to the bytes changed the file")
	}
}

func TestOpenUsesSizeFromDescriptorStat(t *testing.T) {
	data := []byte("original file contents")
	path := writeFile(t, data)
	afterStat = func() {
		fd, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := fd.WriteString(" appended after stat")
		if err := fd.Close(); err != nil {
			t.Fatal(err)
		}
		if writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	t.Cleanup(func() { afterStat = nil })

	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Release()
	if got := string(f.Bytes()); got != string(data) {
		t.Errorf("Bytes() = %q, want the %d bytes measured by stat", got, len(data))
	}
}

// TestMain maps the files that the tests write, which the process may
// write and would otherwise read into memory, so that the tests exercise
// the mappings.
func TestMain(m *testing.M) {
	mapWritable.Store(true)
	os.Exit(m.Run())
}
