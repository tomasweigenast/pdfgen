package subset

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/testutil/heapbudget"
)

// compositeFont returns a minimal TrueType font whose glyphs are given as
// glyf entries: nil is an empty glyph, a list is a composite glyph made of
// those glyph indices at offset (0, 0).
func compositeFont(glyphs [][]uint16) []byte {
	var glyf []byte
	for _, components := range glyphs {
		if components == nil {
			continue
		}
		glyf = append(glyf, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0)
		for i, g := range components {
			flags := uint16(0)
			if i < len(components)-1 {
				flags = compMore
			}
			glyf = binary.BigEndian.AppendUint16(glyf, flags)
			glyf = binary.BigEndian.AppendUint16(glyf, g)
			glyf = append(glyf, 0, 0)
		}
	}
	n := len(glyphs)
	var loca []byte
	off := 0
	for _, components := range glyphs {
		loca = binary.BigEndian.AppendUint32(loca, uint32(off))
		if components != nil {
			off += 10 + 6*len(components)
		}
	}
	loca = binary.BigEndian.AppendUint32(loca, uint32(off))

	head := make([]byte, 54)
	binary.BigEndian.PutUint32(head, 0x00010000)
	binary.BigEndian.PutUint32(head[12:], 0x5F0F3CF5)
	binary.BigEndian.PutUint16(head[18:], 1000)
	binary.BigEndian.PutUint16(head[50:], 1) // long loca
	hhea := make([]byte, 36)
	binary.BigEndian.PutUint32(hhea, 0x00010000)
	binary.BigEndian.PutUint16(hhea[34:], uint16(n))
	hmtx := make([]byte, 4*n)
	maxp := make([]byte, 32)
	binary.BigEndian.PutUint32(maxp, 0x00010000)
	binary.BigEndian.PutUint16(maxp[4:], uint16(n))
	name := []byte{0, 0, 0, 0, 0, 6} // format 0, no records
	post := make([]byte, 32)
	binary.BigEndian.PutUint32(post, 0x00030000)
	return writeSFNT(0x00010000, map[string][]byte{
		"head": head, "hhea": hhea, "hmtx": hmtx, "maxp": maxp, "name": name, "post": post,
		"glyf": glyf, "loca": loca, "cmap": emptyCmap,
	})
}

// subsetWithin subsets glyphs of data and fails t if that takes longer than
// limit or holds more heap than the fuzz budget.
func subsetWithin(t *testing.T, data []byte, glyphs []uint16, limit time.Duration) error {
	t.Helper()
	defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
	done := make(chan error, 1)
	go func() {
		f, err := Parse(data, 0)
		if err == nil {
			_, err = f.Subset(glyphs, Options{})
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(timeLimit(limit)):
		t.Fatal("subsetting does not end")
		return nil
	}
}

func TestSubsetRejectsCompositeThatUsesItself(t *testing.T) {
	self := make([]uint16, 32)
	for i := range self {
		self[i] = 1
	}
	data := compositeFont([][]uint16{nil, self})
	if err := subsetWithin(t, data, []uint16{0, 1}, 10*time.Second); err == nil {
		t.Error("a composite glyph made of itself was subset")
	}
}

func TestSubsetBoundsCompositeExpansion(t *testing.T) {
	// Each level is a composite of 32 copies of the next one: the
	// components of glyph 1, counted with repetitions, number 32^7 while
	// the font holds a few kilobytes.
	const levels = 8
	glyphs := [][]uint16{nil}
	for g := 1; g < levels; g++ {
		next := make([]uint16, 32)
		for i := range next {
			next[i] = uint16(g + 1)
		}
		glyphs = append(glyphs, next)
	}
	glyphs = append(glyphs, nil)
	data := compositeFont(glyphs)
	if err := subsetWithin(t, data, []uint16{0, 1}, 10*time.Second); err == nil {
		t.Error("a composite glyph that expands to billions of components was subset")
	}
}

func TestSubsetKeepsSharedComponents(t *testing.T) {
	// Glyph 1 uses glyph 2 twice and glyph 3 once; glyph 3 uses glyph 2.
	data := compositeFont([][]uint16{nil, {2, 3, 2}, nil, {2}})
	f, err := Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Subset([]uint16{0, 1}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := numGlyphs(t, out); n != 4 {
		t.Errorf("%d glyphs, want 4 (.notdef, the composite and its two components)", n)
	}
}

func TestFontWithExplodingCompositesIsUnsupported(t *testing.T) {
	// Callers embed the whole font when it cannot be subset.
	glyphs := [][]uint16{nil}
	for g := 1; g < 8; g++ {
		next := make([]uint16, 32)
		for i := range next {
			next[i] = uint16(g + 1)
		}
		glyphs = append(glyphs, next)
	}
	glyphs = append(glyphs, nil)
	if _, err := Parse(compositeFont(glyphs), 0); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Parse: %v, want an error wrapping ErrUnsupported", err)
	}
}

func TestCheckCompositesFindsIndirectCycles(t *testing.T) {
	data := compositeFont([][]uint16{nil, {2}, {3, 4}, {1}, nil})
	tables, _, err := readTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	glyf, loca := tables["glyf"], tables["loca"]
	get := func(g uint16) []byte {
		if 4*int(g)+8 > len(loca) {
			return nil
		}
		return glyf[binary.BigEndian.Uint32(loca[4*g:]):binary.BigEndian.Uint32(loca[4*g+4:])]
	}
	if err := checkComposites([]uint16{0, 4}, get); err != nil {
		t.Errorf("simple glyph: %v", err)
	}
	if err := checkComposites([]uint16{0, 3}, get); !errors.Is(err, errCompositeCycle) {
		t.Errorf("glyph 3 -> 1 -> 2 -> 3: %v, want a cycle", err)
	}
}
