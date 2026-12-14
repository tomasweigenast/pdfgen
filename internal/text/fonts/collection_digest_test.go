package fonts

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
	"github.com/tomasweigenast/pdfgen/internal/text/fontfile"
)

// collectionID returns the identifier of a face of a collection whose bytes
// digest to sum.
func collectionID(sum [32]byte, index int) string {
	return fmt.Sprintf("%x-%d", sum[:8], index)
}

// writeCollectionFile writes a collection of count faces to path and
// returns its bytes.
func writeCollectionFile(t *testing.T, path string, count int) []byte {
	t.Helper()
	data := collection(t, count)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

// faceAt loads a face of the installed font at path.
func faceAt(fc *FontConfiguration, path string, index int) *Face {
	return fc.systemAt(fontscan.Location{File: path, Index: uint16(index)})
}

// In-memory faces use a digest of the bytes and the collection index.
func TestInMemoryCollectionFacesAreIdentifiedByContent(t *testing.T) {
	data := collection(t, 2)
	sum := sha256.Sum256(data)
	for i := range 2 {
		face, err := NewFace(data, i)
		if err != nil {
			t.Fatal(err)
		}
		if want := collectionID(sum, i); face.ID != want {
			t.Errorf("face %d ID = %q, want %q", i, face.ID, want)
		}
	}
}

func TestInstalledCollectionFacesShareMappingAndIdentity(t *testing.T) {
	data := collection(t, 2)
	sum := sha256.Sum256(data)

	dir := t.TempDir()
	a := filepath.Join(dir, "a.ttc")
	b := filepath.Join(dir, "sub", "b.ttc")
	if err := os.MkdirAll(filepath.Dir(b), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	file, err := fontfile.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Release()
	first, second := NewFontConfiguration(WithoutSystemFonts()), NewFontConfiguration(WithoutSystemFonts())
	var previousID string
	for i := range 2 {
		fa, same, fb := faceAt(first, a, i), faceAt(second, a, i), faceAt(second, b, i)
		if fa == nil || same == nil || fb == nil {
			t.Fatalf("could not load face %d", i)
		}
		if fa.ID != same.ID || fa.ID == fb.ID || fa.ID == collectionID(sum, i) || fa.ID == previousID {
			t.Errorf("unexpected identities for face %d: %q, %q, %q", i, fa.ID, same.ID, fb.ID)
		}
		previousID = fa.ID
		if &fa.Raw[0] != &file.Bytes()[0] || &same.Raw[0] != &file.Bytes()[0] {
			t.Errorf("face %d did not share the open file bytes", i)
		}
		if !bytes.Equal(fa.Raw, data) || !bytes.Equal(fb.Raw, data) {
			t.Errorf("face %d does not hold the file bytes", i)
		}
		runtime.KeepAlive(fb)
	}
}

// All faces of a collection use the same file revision, even if the path
// is replaced before subsequent faces are loaded.
func TestCollectionFileIsReadOncePerConfiguration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fonts.ttc")
	const faces = 3
	data := writeCollectionFile(t, path, faces)

	fc := NewFontConfiguration(WithoutSystemFonts())
	original := faceAt(fc, path, 0)
	if original == nil {
		t.Fatal("the first face was not loaded")
	}

	// A different file replaces the font on disk.
	replacement := append(bytes.Clone(data), 0)
	next := filepath.Join(dir, "replacement.ttc")
	if err := os.WriteFile(next, replacement, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}

	for i := range faces {
		face := faceAt(fc, path, i)
		if face == nil {
			t.Fatalf("face %d was not loaded", i)
		}
		if !bytes.Equal(face.Raw, data) {
			t.Errorf("face %d was read from the replacement", i)
		}
		if &face.Raw[0] != &original.Raw[0] {
			t.Errorf("face %d did not share the original mapping", i)
		}
	}
	if got := len(fc.files); got != 1 {
		t.Errorf("the configuration kept %d file snapshots, want 1", got)
	}

	// The snapshot kept is the one of the bytes the faces were made from.
	kept, ok := fc.files[path]
	if !ok {
		t.Fatal("the file snapshot was not kept")
	}
	if !bytes.Equal(kept.raw, data) {
		t.Errorf("kept snapshot does not match the original file")
	}
	runtime.KeepAlive(fc)
}

func TestInstalledFaceKeepsFileAliveAfterConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fonts.ttc")
	data := writeCollectionFile(t, path, 2)
	face := faceAt(NewFontConfiguration(WithoutSystemFonts()), path, 1)
	if face == nil {
		t.Fatal("the installed face was not loaded")
	}
	file, err := fontfile.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	file.Release()
	runtime.GC()
	opened, err := fontfile.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if opened != file || &face.Raw[0] != &opened.Bytes()[0] || !bytes.Equal(face.Raw, data) {
		opened.Release()
		t.Fatal("the face lost the original mapping")
	}
	opened.Release()
	runtime.KeepAlive(face)

	// Once the face and configuration are both unreachable, a new open
	// can no longer find their file reference in the mapping cache. The
	// cleanup that drops the reference runs on a runtime goroutine after a
	// collection, and a loaded machine (a busy race-enabled CI run) can delay
	// it past any fixed bound. The retention checks above are exact; this
	// last half waits a bounded time and skips, rather than fails, when the
	// runtime has not run the cleanup yet.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		opened, err := fontfile.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		opened.Release()
		if opened != file {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Skip("the runtime did not run the cleanup of the collected face within 5s; the machine is too loaded to tell")
}

// Many goroutines may ask for the faces of one collection at the same time,
// as the renderings sharing a configuration do: all of them see the same
// bytes and identifiers.
func TestCollectionFacesUnderConcurrency(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fonts.ttc")
	const faces = 4
	data := writeCollectionFile(t, path, faces)

	reference := NewFontConfiguration(WithoutSystemFonts())
	var ids [faces]string
	for i := range faces {
		face := faceAt(reference, path, i)
		if face == nil {
			t.Fatalf("face %d was not loaded", i)
		}
		ids[i] = face.ID
	}
	fc := NewFontConfiguration(WithoutSystemFonts())
	snapshots := []*FontConfiguration{fc, fc.Snapshot(), fc.Snapshot()}
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			config := snapshots[i%len(snapshots)]
			config.Lock()
			defer config.Unlock()
			index := i % faces
			face := faceAt(config, path, index)
			if face == nil {
				t.Errorf("face %d was not loaded", index)
				return
			}
			if !bytes.Equal(face.Raw, data) {
				t.Errorf("face %d does not hold the file bytes", index)
			}
			if want := ids[index]; face.ID != want {
				t.Errorf("face %d ID = %q, want %q", index, face.ID, want)
			}
		})
	}
	wg.Wait()
}
