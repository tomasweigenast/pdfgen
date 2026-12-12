package subset

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"

	gtfont "github.com/tomasweigenast/pdfgen/internal/gotext/font"

	"github.com/tomasweigenast/pdfgen/internal/testutil/heapbudget"
)

// fuzzExecLimit bounds the wall-clock time of one execution of the fuzz
// targets. A legitimate execution takes milliseconds; one that runs for
// tens of seconds is a cost explosion even on a loaded machine, and stopping
// the worker makes the fuzzing coordinator save the input instead of stalling
// until the overall deadline.
const fuzzExecLimit = 30 * time.Second

// watchExecution ends the process with a panic, which the coordinator records
// as a crash of the input being run, if the execution outlives limit. Defer
// the returned stop.
func watchExecution(t *testing.T, limit time.Duration) (stop func()) {
	name := t.Name()
	timer := time.AfterFunc(limit, func() {
		panic(fmt.Sprintf("%s: one execution ran for more than %v", name, limit))
	})
	return func() { timer.Stop() }
}

func FuzzParseAndSubset(f *testing.F) {
	for _, name := range []string{"testfont.otf", "testfont.otb"} {
		data, err := os.ReadFile("../../../../testdata/resources/" + name)
		if err != nil {
			f.Fatalf("read font seed %q: %v", name, err)
		}
		f.Add(data)
	}
	for _, name := range []string{"hinted.otf", "subrs.otf", "cid.otf"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatalf("read font seed %q: %v", name, err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		defer watchExecution(t, timeLimit(fuzzExecLimit))()
		if len(data) > 2<<20 {
			t.Skip()
		}
		font, err := Parse(data, 0)
		if err != nil {
			return
		}
		glyphs := []uint16{0}
		for g := 1; g < font.NumGlyphs() && g < 8; g++ {
			glyphs = append(glyphs, uint16(g))
		}
		_, srcErr := parseTTF(data)
		sourceParses := srcErr == nil
		for _, opts := range []Options{{}, {Hinting: true, KeepNotdef: true}, {KeepCharStrings: true, KeepNotdef: true}, {Blank: true}} {
			out, err := font.Subset(glyphs, opts)
			if err != nil {
				continue
			}
			// The subset is what the PDF embeds: it parses whenever the
			// source does, and glyph i of it is glyphs[i]; composites may
			// add more.
			if _, err := parseTTF(out); err != nil && sourceParses {
				t.Fatalf("%+v: the subset does not parse: %v", opts, err)
			}
			if n, err := GlyphCount(out, 0); err != nil || n < len(glyphs) {
				t.Fatalf("%+v: %d glyphs (%v), want at least %d", opts, n, err, len(glyphs))
			}
		}
		if out, err := FullBlank(data, 0); err == nil && sourceParses {
			if _, err := parseTTF(out); err != nil {
				t.Fatalf("the blank font does not parse: %v", err)
			}
		}
		CIDs(data, 0)
	})
}

func FuzzCIDKeyedCFF(f *testing.F) {
	data, err := os.ReadFile("testdata/cid.otf")
	if err != nil {
		f.Fatal(err)
	}
	tables, _, err := readTables(data, 0)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(tables["CFF "])
	f.Fuzz(func(t *testing.T, table []byte) {
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		defer watchExecution(t, timeLimit(fuzzExecLimit))()
		c, err := parseCIDCFF(table)
		if err != nil {
			return
		}
		glyphs := []uint16{0}
		for g := len(c.charStrings) - 1; g > 0 && len(glyphs) < 8; g-- {
			glyphs = append(glyphs, uint16(g))
		}
		for _, opts := range []Options{{}, {Hinting: true, KeepNotdef: true}, {KeepCharStrings: true, KeepNotdef: true}, {Blank: true}} {
			out, err := c.subset(append(glyphs, 0), opts)
			if err != nil {
				continue
			}
			sub, err := parseCIDCFF(out)
			if err != nil {
				t.Fatalf("%+v: the subset does not parse: %v", opts, err)
			}
			if len(sub.charStrings) != len(glyphs)+1 {
				t.Fatalf("%+v: %d glyphs, want %d", opts, len(sub.charStrings), len(glyphs)+1)
			}
		}
	})
}

func FuzzInstance(f *testing.F) {
	for _, name := range []string{"variable.ttf", "variable.otf"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data, 700.0, 80.0)
	}
	f.Fuzz(func(t *testing.T, data []byte, wght, wdth float64) {
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		defer watchExecution(t, timeLimit(fuzzExecLimit))()
		if len(data) > 2<<20 {
			t.Skip()
		}
		coords := []Coord{{"wght", wght}, {"wdth", wdth}}
		if full, err := FullInstance(data, 0, coords); err == nil {
			if _, err := parseTTF(full); err != nil {
				if _, srcErr := parseTTF(data); srcErr == nil {
					t.Fatalf("the instance does not parse: %v", err)
				}
			}
		}
		font, err := ParseInstance(data, 0, coords)
		if err != nil {
			return
		}
		glyphs := []uint16{0}
		for g := 1; g < font.NumGlyphs() && g < 8; g++ {
			glyphs = append(glyphs, uint16(g))
		}
		out, err := font.Subset(glyphs, Options{KeepNotdef: true})
		if err != nil {
			return
		}
		// Tables the subset copies, such as cmap, may be as broken as
		// in the source: only a source that parses must give a subset
		// that does.
		if _, err := parseTTF(out); err != nil {
			if _, srcErr := parseTTF(data); srcErr == nil {
				t.Fatalf("the subset of the instance does not parse: %v", err)
			}
		}
		font.Subset(glyphs, Options{Hinting: true})
	})
}

// parseTTF parses a font with the parser that reads the fonts of a document.
// A font that makes it panic does not parse: the loader of fonts recovers
// from it and reports the font as malformed.
func parseTTF(data []byte) (face *gtfont.Face, err error) {
	defer func() {
		if r := recover(); r != nil {
			face, err = nil, fmt.Errorf("font parser panic: %v", r)
		}
	}()
	return gtfont.ParseTTF(bytes.NewReader(data))
}
