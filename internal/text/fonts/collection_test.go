package fonts

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
	"github.com/tomasweigenast/pdfgen/internal/gotext/language"
)

// collection returns a font collection of count fonts that share the tables
// of the test font.
func collection(t *testing.T, count int) []byte {
	t.Helper()
	otf := readResource(t, "testfont.otf")
	header := 12 + 4*count
	var out bytes.Buffer
	out.WriteString("ttcf")
	_ = binary.Write(&out, binary.BigEndian, uint32(0x00010000))
	_ = binary.Write(&out, binary.BigEndian, uint32(count))
	for range count {
		_ = binary.Write(&out, binary.BigEndian, uint32(header))
	}
	font := bytes.Clone(otf)
	// Table offsets count from the start of the collection.
	tables := int(binary.BigEndian.Uint16(font[4:]))
	for i := range tables {
		at := 12 + 16*i + 8
		binary.BigEndian.PutUint32(font[at:], binary.BigEndian.Uint32(font[at:])+uint32(header))
	}
	out.Write(font)
	return out.Bytes()
}

func TestFacesOfACollectionShareTheFileData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fonts.ttc")
	data := collection(t, 3)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	fc := NewFontConfiguration(WithoutSystemFonts())
	var first *Face
	for i := range 3 {
		face := fc.systemAt(fontscan.Location{File: path, Index: uint16(i)})
		if face == nil || !bytes.Equal(face.Raw, data) {
			t.Fatalf("face %d does not hold the collection", i)
		}
		if first == nil {
			first = face
		}
		if &face.Raw[0] != &first.Raw[0] {
			t.Errorf("face %d did not reuse the collection bytes", i)
		}
	}
}

func TestInstalledCollectionSnapshotSurvivesFileReplacement(t *testing.T) {
	const faces = 4
	dir := t.TempDir()
	path := filepath.Join(dir, "fonts.ttc")
	data := collection(t, faces)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	desc := Description{Families: []string{"fixture0"}}
	newConfig := func() *FontConfiguration {
		config := NewFontConfiguration(WithoutSystemFonts())
		config.systemOnce.Do(func() {
			for i := range faces {
				fp := fontscan.Footprint{
					Location: fontscan.Location{File: path, Index: uint16(i)},
					Family:   fmt.Sprintf("fixture%d", i),
					Aspect:   desc.aspect(),
					Scripts:  []language.Script{language.Latin},
				}
				fp.Runes.Add('a' + rune(i))
				config.footprints = append(config.footprints, fp)
			}
			config.fontMap = fontscan.NewFontMap(debugLogger{})
			config.fontMap.SetSystemFontLoader(config.loadSystemForScan)
			config.fontMap.AddSystemFonts(config.footprints)
		})
		return config
	}
	query := func(config *FontConfiguration, index int) *Face {
		// Only the first face is requested by name. Later faces are
		// selected by the scanner's script fallback.
		return config.Resolver(desc, "")('a' + rune(index))
	}
	fc := newConfig()
	first := query(fc, 0)
	if first == nil {
		t.Fatal("no face in original file")
	}
	width := textWidth(t, first, 16, "abc")
	firstDocument := fc.Snapshot()
	defer fc.Hold()()

	replacement := bytes.Clone(data)
	directory := int(binary.BigEndian.Uint32(replacement[12:]))
	tables := int(binary.BigEndian.Uint16(replacement[directory+4:]))
	newUpem := uint16(2048)
	if newUpem == first.GoText.Upem() {
		newUpem = 1024
	}
	for i := range tables {
		record := replacement[directory+12+16*i:]
		if string(record[:4]) == "head" {
			offset := int(binary.BigEndian.Uint32(record[8:]))
			binary.BigEndian.PutUint16(replacement[offset+18:], newUpem)
			break
		}
	}
	nextPath := filepath.Join(dir, "replacement.ttc")
	if err := os.WriteFile(nextPath, replacement, 0o600); err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(nextPath, path); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		// File systems with coarse timestamps can give the replacement the
		// same size and modification time as the original.
		if err := os.Chtimes(path, original.ModTime(), original.ModTime()); err != nil {
			t.Fatal(err)
		}
	}

	prefix, _, _ := strings.Cut(first.ID, "-")
	check := func(face *Face, index int) {
		t.Helper()
		if face == nil {
			t.Errorf("face %d was not resolved", index)
			return
		}
		if !bytes.Equal(face.Raw, data) {
			t.Errorf("face %d did not keep the original bytes", index)
			return
		}
		if want := fmt.Sprintf("%s-%d", prefix, index); face.ID != want {
			t.Errorf("face %d ID = %q, want %q", index, face.ID, want)
		}
		if got, want := face.GoText.Upem(), first.GoText.Upem(); got != want {
			t.Errorf("face %d shapes with %d units per em, want %d", index, got, want)
		}
	}
	resolved := query(firstDocument, 1)
	check(resolved, 1)
	if resolved == nil || resolved.GoText != fc.fontMap.ResolveFace('b') {
		t.Fatal("the scanner and rendering configuration loaded different faces")
	}
	if got := textWidth(t, resolved, 16, "abc"); got != width {
		t.Errorf("shaped width after replacement = %g, want %g", got, width)
	}

	for i := range maxKeptSizes + 1 {
		resolved.HB(int32(1024 + i))
	}
	if !fc.Trim() {
		t.Fatal("expected Trim to evict the resolved faces")
	}
	check(query(fc, 1), 1)

	nextDocument := fc.Snapshot()
	var wg sync.WaitGroup
	for _, config := range []*FontConfiguration{fc, firstDocument, nextDocument} {
		for i := range faces {
			wg.Go(func() {
				config.Lock()
				defer config.Unlock()
				check(query(config, i), i)
			})
		}
	}
	wg.Wait()

	fresh := query(newConfig(), 1)
	if fresh == nil || fresh.ID == resolved.ID || fresh.GoText.Upem() != newUpem {
		t.Fatal("a new configuration did not load the replacement")
	}
}
