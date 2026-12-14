//go:build cgo

package harfbuzz

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

const trueType = "../../testdata/resources/vertical/verttt.ttf"

func TestShapeBatchCapacity(t *testing.T) {
	data, err := os.ReadFile(trueType)
	if err != nil {
		t.Fatal(err)
	}
	face, err := NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	font, err := NewFont(face, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer font.Close()
	shaper, err := NewShaper()
	if err != nil {
		t.Fatal(err)
	}
	defer shaper.Close()

	runs := []Run{
		{Text: "xAx", Offset: 1, Length: 1, Direction: LTR, Script: Tag("Latn")},
		{Text: "AA", Length: 2, Direction: TTB, Script: Tag("Latn")},
	}
	counts := make([]int, len(runs))
	n, err := shaper.Shape(font, runs, nil, counts)
	if err != ErrShortBuffer || n != 3 || counts[0] != 1 || counts[1] != 2 {
		t.Fatalf("size query = (%d, %v), counts %v", n, err, counts)
	}
	dst := make([]Glyph, n)
	n, err = shaper.Shape(font, runs, dst, counts)
	if err != nil || n != len(dst) || dst[0].ID == 0 || dst[0].Cluster != 1 ||
		dst[1].YAdvance >= 0 || dst[2].Cluster != 1 {
		t.Fatalf("shape = (%d, %v), glyphs %+v", n, err, dst)
	}
}

func TestInvalidFace(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("invalid"), make([]byte, 40)} {
		if _, err := NewFace(data, 0); err != ErrInvalidFont {
			t.Errorf("NewFace(%x) = %v", data, err)
		}
	}
}

func TestFaceBackingLifetime(t *testing.T) {
	data := readFixture(t, trueType)
	releases := 0
	face, err := NewFaceWithRelease(data, 0, func() { releases++ })
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	if face.Upem() != 1000 || face.GlyphCount() < 3 || face.AxisCount() != 0 {
		t.Fatalf("unexpected face properties: %d UPEM, %d glyphs, %d axes", face.Upem(), face.GlyphCount(), face.AxisCount())
	}
	font := openTestFont(t, face)
	shaper := openTestShaper(t)
	face.Close()
	face.Close()
	runtime.GC()
	if releases != 0 {
		t.Fatal("backing storage released with a live font")
	}
	runs := []Run{{Text: "A", Length: 1, Direction: LTR}}
	var dst [1]Glyph
	var counts [1]int
	if n, err := shaper.Shape(font, runs, dst[:], counts[:]); err != nil || n != 1 || dst[0].ID == 0 {
		t.Fatalf("shape after closing face: %d, %v, %v", n, err, dst)
	}
	if _, err := NewFont(face, 0, 0, nil); err != ErrClosed {
		t.Fatalf("NewFont after Close: %v", err)
	}
	font.Close()
	font.Close()
	if releases != 1 {
		t.Fatalf("backing storage released %d times", releases)
	}
	if _, err := shaper.Shape(font, runs, dst[:], counts[:]); err != ErrClosed {
		t.Fatalf("shape after closing font: %v", err)
	}
}

func TestMalformedInputs(t *testing.T) {
	data := readFixture(t, trueType)
	badSpan := bytes.Clone(data)
	binary.BigEndian.PutUint32(badSpan[20:], math.MaxUint32)
	for _, tc := range []struct {
		name  string
		data  []byte
		index uint32
	}{
		{"short header", data[:11], 0},
		{"short directory", data[:40], 0},
		{"short table", data[:len(data)-8], 0},
		{"table offset", badSpan, 0},
		{"single face index", data, 1},
		{"collection index", readFixture(t, "testdata/vertical.ttc"), math.MaxUint32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewFace(tc.data, tc.index); err != ErrInvalidFont {
				t.Fatalf("NewFace = %v", err)
			}
		})
	}

	face := openTestFace(t, data, 0)
	for _, glyphs := range [][]uint32{{math.MaxUint32}, {face.GlyphCount()}, {1, 1}} {
		if _, err := NewSubset(face, glyphs, 0); err != ErrInvalidInput {
			t.Errorf("NewSubset(%v) = %v", glyphs, err)
		}
	}
	if _, err := NewFont(face, 0, 0, []int32{1}); err != ErrInvalidInput {
		t.Errorf("coordinate count: %v", err)
	}
	font := openTestFont(t, face)
	shaper := openTestShaper(t)
	for _, run := range []Run{
		{Text: "A", Offset: -1, Length: 1, Direction: LTR},
		{Text: "A", Offset: 1, Length: math.MaxInt, Direction: LTR},
		{Text: "é", Offset: 1, Length: 1, Direction: LTR},
		{Text: "é", Offset: 0, Length: 1, Direction: LTR},
		{Text: "A", Length: 1, Direction: 1},
		{Text: "A", Length: 1, Direction: LTR, Flags: 1 << 30},
		{Text: "A", Length: 1, Direction: LTR, Features: []Feature{{Start: 2, End: 1}}},
	} {
		if _, err := shaper.Shape(font, []Run{run}, nil, make([]int, 1)); err != ErrInvalidInput {
			t.Errorf("Shape(%+v) = %v", run, err)
		}
	}
}

func TestConcurrentShape(t *testing.T) {
	face := openTestFace(t, readFixture(t, "testdata/arabic.ttf"), 0)
	font := openTestFont(t, face)
	text := "مرحبا بالعالم"
	runs := []Run{{Text: text, Length: len(text), Direction: RTL, Script: Tag("Arab"), Language: "ar"}}
	var counts [1]int
	want := make([]Glyph, 32)
	n, err := openTestShaper(t).Shape(font, runs, want, counts[:])
	if err != nil || n == 0 {
		t.Fatalf("initial Shape = (%d, %v)", n, err)
	}
	want = want[:n]

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			shaper, err := NewShaper()
			if err != nil {
				t.Error(err)
				return
			}
			defer shaper.Close()
			// Exercise creation and destruction of other fonts while Shape
			// shares the same immutable face and font across workers.
			other, err := NewFont(face, 512, 512, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer other.Close()
			var dst [32]Glyph
			var counts [1]int
			for range 100 {
				n, err := shaper.Shape(font, runs, dst[:], counts[:])
				if err != nil || !slices.Equal(dst[:n], want) {
					t.Errorf("concurrent Shape = (%d, %v), glyphs %v", n, err, dst[:n])
					return
				}
			}
		})
	}
	wg.Wait()
}

func paragraph(t testing.TB) (*Font, *Shaper, []Run, []Glyph, []int) {
	t.Helper()
	font := openTestFont(t, openTestFace(t, readFixture(t, "testdata/dejavu.ttf"), 0))
	shaper := openTestShaper(t)
	line := "The quick brown fox jumps over the lazy dog. AVATAR Wave Toffee, office 0123456789. "
	text := strings.Repeat(line, 6)
	runs := make([]Run, 6)
	for i := range runs {
		runs[i] = Run{
			Text: text, Offset: i * len(line), Length: len(line), Direction: LTR,
			Script: Tag("Latn"), Language: "en",
		}
	}
	runs[0].Flags = BeginningOfText
	runs[len(runs)-1].Flags = EndOfText
	dst, counts := make([]Glyph, len(text)), make([]int, len(runs))
	if n, err := shaper.Shape(font, runs, dst, counts); n == 0 || err != nil {
		t.Fatalf("warm shape: %d, %v", n, err)
	}
	return font, shaper, runs, dst, counts
}

func TestShapeReusesGoStorage(t *testing.T) {
	font, shaper, runs, dst, counts := paragraph(t)
	if n := testing.AllocsPerRun(100, func() {
		if _, err := shaper.Shape(font, runs, dst, counts); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatalf("allocations per batch = %g", n)
	}
}

func BenchmarkShapeParagraph(b *testing.B) {
	font, shaper, runs, dst, counts := paragraph(b)
	b.ReportAllocs()
	b.SetBytes(int64(len(runs[0].Text)))
	for b.Loop() {
		if _, err := shaper.Shape(font, runs, dst, counts); err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzFaceShape(f *testing.F) {
	f.Add(readFixture(f, trueType), "AéB")
	f.Add(readFixture(f, "../../testdata/resources/vertical/vertcff.otf"), "AB")
	f.Add(readFixture(f, "testdata/vertical.ttc"), "漢あ")
	f.Add([]byte("bad"), "ខ្មែរ")
	f.Fuzz(func(t *testing.T, data []byte, text string) {
		if len(data) > 4<<20 || len(text) > 64<<10 {
			t.Skip()
		}
		face, err := NewFace(data, 0)
		if err != nil {
			return
		}
		defer face.Close()
		font := openTestFont(t, face)
		shaper := openTestShaper(t)
		runs := []Run{{Text: text, Length: len(text), Direction: LTR}}
		var dst [16]Glyph
		var counts [1]int
		n, err := shaper.Shape(font, runs, dst[:], counts[:])
		if err == ErrShortBuffer {
			if n <= len(dst) || counts[0] != n {
				t.Fatalf("inconsistent output capacity: %d, %v", n, counts)
			}
			// Bound the allocation independently of the native return value.
			if n <= 4*len(text)+16 {
				n2, err := shaper.Shape(font, runs, make([]Glyph, n), counts[:])
				if err != nil || n2 != n {
					t.Fatalf("retry: %d, %v, want %d glyphs", n2, err, n)
				}
			}
		}
	})
}

func readFixture(t testing.TB, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func openTestFace(t testing.TB, data []byte, index uint32) *Face {
	t.Helper()
	face, err := NewFace(data, index)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(face.Close)
	return face
}

func openTestFont(t testing.TB, face *Face) *Font {
	t.Helper()
	font, err := NewFont(face, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(font.Close)
	return font
}

func openTestShaper(t testing.TB) *Shaper {
	t.Helper()
	shaper, err := NewShaper()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(shaper.Close)
	return shaper
}
