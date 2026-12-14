// Package fontfile gives the bytes of a font file without copying the whole
// file into the Go heap.
//
// On Unix systems a file is mapped read-only and shared with mmap, so only
// the pages that are actually touched count towards the resident set. On
// other systems the file is read with os.ReadFile behind the same API.
//
// # Lifetime
//
// A *File is reference counted. Open returns a file holding one reference;
// Retain adds one and Release drops one. When the last reference is released
// the mapping is unmapped and the file leaves the cache. Every Open or Retain
// must be paired with exactly one Release. Misuse fails loudly: Bytes, Table,
// Retain or Release on a fully released file panic instead of touching
// unmapped memory. Slices returned by Bytes and Table alias the mapping and
// must not be used after the final Release; copy anything that must outlive
// it.
//
// # Sharing
//
// Open keeps a process-wide cache keyed by cleaned path, size, modification
// time and, on Unix and Windows, the file's identity on its volume. While a file is open, further Opens of the same,
// unchanged file return the same *File, so two documents, or two faces of one
// collection, share one mapping. A file that changed on disk gets a new
// mapping; the old one lives on until its holders release it.
//
// # SIGBUS risk and which files are mapped
//
// A mapped file that another process truncates while it is mapped makes later
// reads of the missing pages fault with SIGBUS, which crashes the process and
// cannot be recovered. For that reason only files found by the system font
// index or in configured font directories are opened through this package;
// font data that comes from documents, URLs or other untrusted locations is
// read into memory instead. Writing fonts in place while a render runs is
// not supported.
package fontfile

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type key struct {
	path  string
	size  int64
	mtime time.Time
	dev   uint64
	ino   uint64
}

// File is an opened font file. Use it through Open, Retain and Release.
type File struct {
	key   key
	data  []byte
	refs  int // guarded by mu
	unmap func([]byte) error
}

var (
	mu    sync.Mutex
	cache = map[key]*File{}
)

// Open returns the font file at path holding one reference. Release it when
// done.
func Open(path string) (*File, error) {
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("fontfile: %s is not a regular file", path)
	}
	dev, ino := fileID(path, st)
	k := key{path, st.Size(), st.ModTime(), dev, ino}
	mu.Lock()
	if f := cache[k]; f != nil {
		f.refs++
		mu.Unlock()
		return f, nil
	}
	mu.Unlock()

	data, unmap, err := load(path)
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	if f := cache[k]; f != nil { // lost a race: keep the cached one
		f.refs++
		if unmap != nil {
			_ = unmap(data)
		}
		return f, nil
	}
	f := &File{key: k, data: data, refs: 1, unmap: unmap}
	cache[k] = f
	return f, nil
}

// Retain adds a reference and returns f.
func (f *File) Retain() *File {
	mu.Lock()
	defer mu.Unlock()
	f.check()
	f.refs++
	return f
}

// Release drops a reference. The last Release unmaps the file.
func (f *File) Release() {
	mu.Lock()
	defer mu.Unlock()
	f.check()
	f.refs--
	if f.refs > 0 {
		return
	}
	if cache[f.key] == f {
		delete(cache, f.key)
	}
	data := f.data
	f.data = nil
	if f.unmap != nil {
		_ = f.unmap(data)
	}
}

func (f *File) check() {
	if f.refs <= 0 {
		panic("fontfile: use of " + f.key.path + " after final Release")
	}
}

// Bytes returns the whole file. The slice is valid until the final Release.
func (f *File) Bytes() []byte {
	mu.Lock()
	defer mu.Unlock()
	f.check()
	return f.data
}

// Path returns the cleaned path the file was opened with.
func (f *File) Path() string { return f.key.path }

// Version identifies the state of the file on disk that f holds: two Files
// with the same path and Version hold the same bytes.
func (f *File) Version() string {
	k := f.key
	return fmt.Sprintf("%d %d %d %d", k.size, k.mtime.UnixNano(), k.dev, k.ino)
}

// NumFaces returns the number of faces: the count of a TrueType collection,
// 1 for a single font, and 0 when the data is too short to tell.
func (f *File) NumFaces() int {
	b := f.Bytes()
	if len(b) < 12 {
		return 0
	}
	if string(b[:4]) != "ttcf" {
		return 1
	}
	n := binary.BigEndian.Uint32(b[8:])
	if uint64(n) > uint64(len(b)-12)/4 {
		return 0
	}
	return int(n)
}

// FaceOffset returns the offset of the table directory of face i.
func (f *File) FaceOffset(i int) (uint32, bool) {
	b := f.Bytes()
	if i < 0 || i >= f.NumFaces() {
		return 0, false
	}
	if string(b[:4]) != "ttcf" {
		return 0, true
	}
	return binary.BigEndian.Uint32(b[12+4*i:]), true
}

// Table returns the table tag of face i, or nil when the face or table is
// missing or the directory is malformed. Only the directory is parsed.
func (f *File) Table(i int, tag string) []byte {
	off, ok := f.FaceOffset(i)
	if !ok || len(tag) != 4 {
		return nil
	}
	b := f.Bytes()
	if uint64(off)+12 > uint64(len(b)) {
		return nil
	}
	n := int(binary.BigEndian.Uint16(b[off+4:]))
	recs := uint64(off) + 12
	if recs+uint64(n)*16 > uint64(len(b)) {
		return nil
	}
	for j := range n {
		r := b[recs+uint64(j)*16:]
		if string(r[:4]) != tag {
			continue
		}
		start := uint64(binary.BigEndian.Uint32(r[8:]))
		end := start + uint64(binary.BigEndian.Uint32(r[12:]))
		if end > uint64(len(b)) {
			return nil
		}
		return b[start:end:end]
	}
	return nil
}
