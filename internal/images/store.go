package images

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store keeps the bytes of images, by key, between the moment an image is
// loaded and the moment it is written to a PDF. Implementations are safe for
// concurrent use.
type Store interface {
	// Put stores data under key, replacing what was there. The store keeps
	// its own copy: the caller may change data afterwards.
	Put(key string, data []byte) error
	// Get returns the data stored under key. The caller must not change it.
	Get(key string) ([]byte, error)
}

// storeKey names the data of an image in a store: the image ID, the kind of
// data and the maximum DPI of the rendering, empty when there is none.
func storeKey(id, slot string, dpi int) string {
	d := ""
	if dpi != 0 {
		d = fmt.Sprint(dpi)
	}
	return id + "-" + slot + "-" + d
}

type memoryStore struct {
	mu   sync.RWMutex
	data map[string][]byte
}

// NewMemoryStore returns a store that keeps the bytes in memory.
func NewMemoryStore() Store { return &memoryStore{data: make(map[string][]byte)} }

func (s *memoryStore) Put(key string, data []byte) error {
	c := make([]byte, len(data))
	copy(c, data)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = c
	return nil
}

func (s *memoryStore) Get(key string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, ok := s.data[key]
	if !ok {
		return nil, fmt.Errorf("no image data stored for %s", key)
	}
	return data, nil
}

// DiskStore keeps the bytes in files of a folder, each named after the MD5
// sum of its key in hexadecimal.
type DiskStore struct {
	dir    string
	mu     sync.Mutex
	paths  map[string]struct{}
	closed bool
	// locks serialize the accesses to each file: Windows cannot replace a
	// file that another goroutine has open.
	locks sync.Map
}

func (s *DiskStore) lock(path string) *sync.RWMutex {
	l, _ := s.locks.LoadOrStore(path, new(sync.RWMutex))
	return l.(*sync.RWMutex)
}

// NewDiskStore returns a store writing in dir, which is created if needed.
func NewDiskStore(dir string) (*DiskStore, error) {
	// An absolute path keeps working after the working directory changes.
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &DiskStore{dir: dir, paths: make(map[string]struct{})}, nil
}

func (s *DiskStore) path(key string) string {
	sum := md5.Sum([]byte(key))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:]))
}

// Put writes data to a temporary file renamed over the key's file, so that
// a concurrent Get reads either the old or the new data in full.
func (s *DiskStore) Put(key string, data []byte) error {
	path := s.path(key)
	l := s.lock(path)
	l.Lock()
	defer l.Unlock()
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("image cache is closed")
	}
	tmp, err := os.CreateTemp(s.dir, ".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	s.mu.Lock()
	closed = s.closed
	if !closed {
		s.paths[path] = struct{}{}
	}
	s.mu.Unlock()
	if closed {
		_ = os.Remove(path)
		return errors.New("image cache is closed")
	}
	return nil
}

// Get reads the key's file.
func (s *DiskStore) Get(key string) ([]byte, error) {
	path := s.path(key)
	l := s.lock(path)
	l.RLock()
	defer l.RUnlock()
	return os.ReadFile(path)
}

// Close removes the files the store wrote, then the folder if it is left
// empty. Errors are ignored, and Close can be called more than once. Later
// calls to Put fail.
func (s *DiskStore) Close() error {
	s.mu.Lock()
	s.closed = true
	paths := s.paths
	s.paths = make(map[string]struct{})
	s.mu.Unlock()
	for path := range paths {
		l := s.lock(path)
		l.Lock()
		_ = os.Remove(path)
		l.Unlock()
	}
	_ = os.Remove(s.dir)
	return nil
}
