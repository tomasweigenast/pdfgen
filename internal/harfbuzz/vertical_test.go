//go:build cgo

package harfbuzz

import (
	"slices"
	"testing"
)

// Shaping from top to bottom subtracts each glyph's vertical origin from its
// offsets. Adding the origins back leaves only the font's own adjustments,
// which are none for fonts without vertical positioning, with or without
// vertical metrics.
func TestAddVerticalOrigins(t *testing.T) {
	for _, path := range []string{
		"../../testdata/resources/vertical/verttt.ttf",
		"../../testdata/resources/vertical/vertcff.otf",
		"../../testdata/resources/vertical/vorgtt.ttf",
		"../../testdata/resources/vertical/novert.ttf",
		"../../testdata/resources/testfont.otf",
	} {
		t.Run(path, func(t *testing.T) {
			face := openTestFace(t, readFixture(t, path), 0)
			font, err := NewFont(face, 10240, 10240, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer font.Close()
			shaper := openTestShaper(t)
			text := "AB あ"
			dst := make([]Glyph, 16)
			var counts [1]int
			n, err := shaper.Shape(font, []Run{{
				Text: text, Length: len(text), Direction: TTB, ClusterLevel: MonotoneCharacters,
			}}, dst, counts[:])
			if err != nil {
				t.Fatal(err)
			}
			glyphs := dst[:n]
			shifted := false
			for _, g := range glyphs {
				shifted = shifted || g.XOffset != 0 || g.YOffset != 0
			}
			if !shifted {
				t.Fatalf("glyphs %+v have no origin subtracted", glyphs)
			}
			if err := font.AddVerticalOrigins(glyphs); err != nil {
				t.Fatal(err)
			}
			for i, g := range glyphs {
				if g.XOffset != 0 || g.YOffset != 0 {
					t.Errorf("glyph %d = %+v, want no offset", i, g)
				}
			}
		})
	}
}

func TestAddVerticalOriginsClosedFont(t *testing.T) {
	face := openTestFace(t, readFixture(t, "../../testdata/resources/testfont.otf"), 0)
	font, err := NewFont(face, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := font.AddVerticalOrigins(nil); err != nil {
		t.Errorf("no glyphs: %v", err)
	}
	font.Close()
	if err := font.AddVerticalOrigins(make([]Glyph, 1)); err != ErrClosed {
		t.Errorf("closed font: %v, want ErrClosed", err)
	}
	var zero *Font
	if err := zero.AddVerticalOrigins(nil); err != ErrClosed {
		t.Errorf("nil font: %v, want ErrClosed", err)
	}
}

// ShapeEach shapes each run with its own font in one call, as Shape does
// run by run, and adds the vertical origins of the runs that ask for them.
func TestShapeEach(t *testing.T) {
	var fonts []*Font
	var runs []Run
	text := "AB あ"
	for i, path := range []string{
		"../../testdata/resources/vertical/verttt.ttf",
		"../../testdata/resources/vertical/vertcff.otf",
		"../../testdata/resources/testfont.otf",
	} {
		face := openTestFace(t, readFixture(t, path), 0)
		font, err := NewFont(face, int32(10240+i*1024), int32(10240+i*1024), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer font.Close()
		for _, run := range []Run{
			{Text: text, Length: len(text), Direction: LTR, ClusterLevel: MonotoneCharacters},
			{Text: text, Length: len(text), Direction: TTB, ClusterLevel: MonotoneCharacters},
			{Text: text, Length: len(text), Direction: TTB, ClusterLevel: MonotoneCharacters, VerticalOrigins: true},
		} {
			fonts = append(fonts, font)
			runs = append(runs, run)
		}
	}
	// The first font again, after the others.
	fonts = append(fonts, fonts[0])
	runs = append(runs, runs[2])

	shaper := openTestShaper(t)
	counts := make([]int, len(runs))
	n, err := shaper.ShapeEach(fonts, runs, nil, counts)
	if err != ErrShortBuffer {
		t.Fatalf("no room: %v, want ErrShortBuffer", err)
	}
	dst := make([]Glyph, n)
	if _, err := shaper.ShapeEach(fonts, runs, dst, counts); err != nil {
		t.Fatal(err)
	}
	at := 0
	for i, run := range runs {
		got := dst[at : at+counts[i]]
		at += counts[i]
		want := make([]Glyph, 16)
		var count [1]int
		plain := run
		plain.VerticalOrigins = false
		m, err := shaper.Shape(fonts[i], []Run{plain}, want, count[:])
		if err != nil {
			t.Fatal(err)
		}
		want = want[:m]
		if run.VerticalOrigins {
			if err := fonts[i].AddVerticalOrigins(want); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("run %d: %+v, want %+v", i, got, want)
		}
	}
}

func TestShapeEachInvalid(t *testing.T) {
	face := openTestFace(t, readFixture(t, "../../testdata/resources/testfont.otf"), 0)
	font, err := NewFont(face, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	shaper := openTestShaper(t)
	run := Run{Text: "a", Length: 1, Direction: LTR}
	counts := make([]int, 2)
	if _, err := shaper.ShapeEach([]*Font{font}, []Run{run, run}, nil, counts); err != ErrInvalidInput {
		t.Errorf("fewer fonts than runs: %v, want ErrInvalidInput", err)
	}
	if _, err := shaper.ShapeEach([]*Font{font, nil}, []Run{run, run}, nil, counts); err != ErrClosed {
		t.Errorf("nil font: %v, want ErrClosed", err)
	}
	font.Close()
	if _, err := shaper.ShapeEach([]*Font{font}, []Run{run}, nil, counts); err != ErrClosed {
		t.Errorf("closed font: %v, want ErrClosed", err)
	}
}

func TestShapeEachEmpty(t *testing.T) {
	shaper := openTestShaper(t)
	for _, fonts := range [][]*Font{nil, {}} {
		if n, err := shaper.ShapeEach(fonts, nil, nil, nil); n != 0 || err != nil {
			t.Errorf("ShapeEach(%v) = %d, %v", fonts, n, err)
		}
	}
}

func TestFaceHasGlyph(t *testing.T) {
	face := openTestFace(t, readFixture(t, "testdata/arabic.ttf"), 0)
	for _, c := range []struct {
		r    rune
		want bool
	}{{'ب', true}, {'-', false}, {'‐', false}, {-1, false}, {0x110000, false}} {
		if got := face.HasGlyph(c.r); got != c.want {
			t.Errorf("HasGlyph(%U) = %v, want %v", c.r, got, c.want)
		}
	}
	face.Close()
	if face.HasGlyph('ب') {
		t.Error("a closed face has glyphs")
	}
	var zero *Face
	if zero.HasGlyph('a') {
		t.Error("a nil face has glyphs")
	}
}
