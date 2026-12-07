package images

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func testStores(t *testing.T) map[string]Store {
	disk, err := NewDiskStore(filepath.Join(t.TempDir(), "cache"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = disk.Close() })
	return map[string]Store{"memory": NewMemoryStore(), "disk": disk}
}

func TestStorePutGet(t *testing.T) {
	for name, s := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			if err := s.Put("a-source-", []byte("first")); err != nil {
				t.Fatal(err)
			}
			if err := s.Put("b-source-", []byte("second")); err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]string{"a-source-": "first", "b-source-": "second"} {
				got, err := s.Get(key)
				if err != nil || string(got) != want {
					t.Errorf("Get(%q) = %q, %v; want %q", key, got, err, want)
				}
			}
			if _, err := s.Get("missing"); err == nil {
				t.Error("Get of a missing key succeeded")
			}
			if err := s.Put("a-source-", []byte("replaced")); err != nil {
				t.Fatal(err)
			}
			if got, _ := s.Get("a-source-"); string(got) != "replaced" {
				t.Errorf("Get after a second Put = %q", got)
			}
		})
	}
}

func TestMemoryStoreKeepsItsOwnCopy(t *testing.T) {
	s := NewMemoryStore()
	data := []byte("abc")
	_ = s.Put("k", data)
	data[0] = 'x'
	if got, _ := s.Get("k"); string(got) != "abc" {
		t.Errorf("Get = %q after the caller changed its slice", got)
	}
}

func TestDiskStoreNamesFilesAfterTheKeyHash(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	s, err := NewDiskStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}
	if err := s.Put("id-stream-96", []byte("data")); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum([]byte("id-stream-96"))
	got, err := os.ReadFile(filepath.Join(dir, hex.EncodeToString(sum[:])))
	if err != nil || string(got) != "data" {
		t.Fatalf("file = %q, %v", got, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("folder holds %d entries, want 1", len(entries))
	}
}

func TestDiskStoreCloseRemovesItsFiles(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "cache")
	s, err := NewDiskStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Put("a", []byte("1"))
	_ = s.Put("b", []byte("2"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("folder still there after Close: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}

	// A folder holding other files keeps them and is not removed.
	other := filepath.Join(parent, "shared")
	s, err = NewDiskStore(other)
	if err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(other, "keep.txt")
	_ = os.WriteFile(keep, []byte("x"), 0o600)
	_ = s.Put("a", []byte("1"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(other)
	if len(entries) != 1 || entries[0].Name() != "keep.txt" {
		t.Errorf("folder holds %v, want only keep.txt", entries)
	}
}

func TestDiskStoreConcurrentPuts(t *testing.T) {
	s, err := NewDiskStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	data := bytes.Repeat([]byte("0123456789"), 10000)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				if err := s.Put("same", data); err != nil {
					t.Error(err)
				}
				if got, err := s.Get("same"); err != nil || !bytes.Equal(got, data) {
					t.Errorf("Get returned %d bytes, %v", len(got), err)
				}
			}
		}()
	}
	wg.Wait()
}

func TestDiskStorePutAfterCloseFails(t *testing.T) {
	s, err := NewDiskStore(filepath.Join(t.TempDir(), "c"))
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if err := s.Put("a", []byte("1")); err == nil {
		t.Error("Put after Close succeeded")
	}
}

func TestDiskStoreKeepsWorkingAfterChdir(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	s, err := NewDiskStore("cache")
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Put("a", []byte("1"))
	t.Chdir(t.TempDir())
	if got, err := s.Get("a"); err != nil || string(got) != "1" {
		t.Errorf("Get after chdir = %q, %v", got, err)
	}
	_ = s.Close()
	if _, err := os.Stat(filepath.Join(base, "cache")); !os.IsNotExist(err) {
		t.Errorf("folder left after Close: %v", err)
	}
}
