package subset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil/heapbudget"
)

func TestSparseSubset(t *testing.T) {
	nested := compositeFont([][]uint16{nil, {3, 2, 3}, {4}, nil, nil})
	ttc := sparseTestCollection(nested, compositeFont([][]uint16{nil, {2}, nil}))
	caps, err := os.ReadFile("../../../../testdata/resources/caps/testcaps.ttf")
	if err != nil {
		t.Fatal(err)
	}
	static, err := os.ReadFile("testdata/variable-700.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		data   []byte
		index  int
		glyphs []uint16
	}{
		{name: "nested and shared components", data: nested, glyphs: []uint16{0, 1, 0, 3}},
		{name: "collection first face", data: ttc, glyphs: []uint16{0, 2, 1}},
		{name: "collection second face", data: ttc, index: 1, glyphs: []uint16{0, 1}},
		{name: "caps", data: caps, glyphs: []uint16{0, 3, 1, 0}},
		{name: "static instance", data: static, glyphs: []uint16{0, 1, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkSparseSubset(t, tc.data, tc.index, tc.glyphs)
		})
	}
}

func TestSparseSubsetAllGlyphSets(t *testing.T) {
	caps, err := os.ReadFile("../../../../testdata/resources/caps/testcaps.ttf")
	if err != nil {
		t.Fatal(err)
	}
	static, err := os.ReadFile("testdata/variable-700.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{name: "caps", data: caps},
		{name: "static instance", data: static},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := OpenSparse(tc.data, 0)
			if f == nil {
				t.Fatal("valid static face declined")
			}
			full, err := Parse(tc.data, 0)
			if err != nil {
				t.Fatal(err)
			}
			n := len(f.offsets) - 1
			sets := [][]uint16{{0}, {0, 1}}
			for g := 1; g < n; g++ {
				sets = append(sets, []uint16{0, uint16(g)})
			}
			all := make([]uint16, n)
			for g := range all {
				all[g] = uint16(g)
			}
			sets = append(sets, all)
			for _, glyphs := range sets {
				for _, opts := range []Options{{}, {Hinting: true}, {KeepNotdef: true}, {
					Hinting: true, KeepNotdef: true,
				}, {Blank: true}} {
					want, err := full.Subset(glyphs, opts)
					if err != nil {
						t.Fatalf("regular subset of %v with %+v: %v", glyphs, opts, err)
					}
					got, err := f.Subset(glyphs, opts)
					if err != nil || !bytes.Equal(got, want) {
						t.Fatalf("selective subset of %v with %+v: %d bytes, want %d identical bytes (%v)", glyphs, opts, len(got), len(want), err)
					}
				}
			}
		})
	}
}

func TestSparseSubsetEarlyOS2Heights(t *testing.T) {
	data, err := os.ReadFile("../../../../testdata/resources/caps/testcaps.ttf")
	if err != nil {
		t.Fatal(err)
	}
	tables, version, err := readTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	// An early OS/2 table makes the parser estimate the x and cap heights
	// from the outlines, a check the selective path must keep.
	os2 := append([]byte(nil), tables["OS/2"][:86]...)
	binary.BigEndian.PutUint16(os2, 1)
	tables["OS/2"] = os2
	data = writeSFNT(version, tables)

	f := OpenSparse(data, 0)
	if f == nil {
		t.Fatal("valid face with an early OS/2 table declined")
	}
	if f.metadata.OS2 == nil || f.metadata.OS2.Version != 1 {
		t.Fatalf("OS/2 version %v, want 1", f.metadata.OS2)
	}
	checkSparseSubset(t, data, 0, []uint16{0, 3, 1, 8})
}

func TestSparseRejectsMalformedDirectories(t *testing.T) {
	face := compositeFont([][]uint16{nil, {2}, nil})
	ttc := sparseTestCollection(face)
	copy32 := func(data []byte, off int, value uint32) []byte {
		out := append([]byte(nil), data...)
		binary.BigEndian.PutUint32(out[off:], value)
		return out
	}
	copy16 := func(data []byte, off int, value uint16) []byte {
		out := append([]byte(nil), data...)
		binary.BigEndian.PutUint16(out[off:], value)
		return out
	}
	for _, tc := range []struct {
		name  string
		data  []byte
		index int
	}{
		{name: "short header", data: face[:8]},
		{name: "collection count beyond file", data: copy32(ttc, 8, 1<<20)},
		{name: "collection face offset beyond file", data: copy32(ttc, 12, 0xFFFFFFFF)},
		{name: "collection negative index", data: ttc, index: -1},
		{name: "collection index beyond count", data: ttc, index: 2},
		{name: "table count beyond file", data: copy16(face, 4, 0xFFFF)},
		{name: "table offset beyond file", data: copy32(face, 20, 0xFFFFFFF0)},
		{name: "table length wraps around", data: copy32(face, 24, 0xFFFFFFF0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := readTables(tc.data, tc.index); err == nil {
				t.Fatal("malformed directory accepted")
			}
			if OpenSparse(tc.data, tc.index) != nil {
				t.Fatal("malformed font selected for selective subsetting")
			}
		})
	}
}

func TestSparseSubsetCorpus(t *testing.T) {
	dir := os.Getenv("PDFGEN_SUBSET_TEST_ASSETS")
	if dir == "" {
		t.Skip("set PDFGEN_SUBSET_TEST_ASSETS to run the optional font corpus")
	}
	for _, name := range []string{
		"DejaVuSans.ttf", "DejaVuSansMono.ttf", "DejaVuSerif.ttf",
		"NotoSansArabic-Regular.ttf", "NotoSansDevanagari-Regular.ttf",
	} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			checkSparseSubset(t, data, 0, []uint16{0, 37, 21, 5, 0, 150, 211})
		})
	}
}

func checkSparseSubset(t *testing.T, data []byte, index int, glyphs []uint16) {
	t.Helper()
	f := OpenSparse(data, index)
	if f == nil {
		t.Fatal("valid static face declined")
	}
	full, err := Parse(data, index)
	if err != nil {
		t.Fatal(err)
	}
	for _, opts := range []Options{{}, {Hinting: true}, {KeepNotdef: true}, {
		Hinting: true, KeepNotdef: true,
	}, {Blank: true}} {
		want, err := full.Subset(glyphs, opts)
		if err != nil {
			t.Fatalf("regular subset with %+v: %v", opts, err)
		}
		got, err := f.Subset(glyphs, opts)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("selective subset with %+v: %d bytes, want %d identical bytes (%v)", opts, len(got), len(want), err)
		}
	}
}

func sparseTestCollection(faces ...[]byte) []byte {
	header := make([]byte, 12+4*len(faces))
	copy(header, "ttcf")
	binary.BigEndian.PutUint32(header[4:], 0x10000)
	binary.BigEndian.PutUint32(header[8:], uint32(len(faces)))
	out := header
	for i, face := range faces {
		offset := len(out)
		binary.BigEndian.PutUint32(out[12+4*i:], uint32(offset))
		out = append(out, face...)
		for j := range int(binary.BigEndian.Uint16(face[4:])) {
			record := out[offset+12+16*j:]
			binary.BigEndian.PutUint32(record[8:], uint32(offset)+binary.BigEndian.Uint32(record[8:]))
		}
	}
	return out
}

func TestSparseRejectsInvalidGlyphRanges(t *testing.T) {
	for name, corrupt := range map[string]func(map[string][]byte){
		"truncated loca": func(tables map[string][]byte) {
			tables["loca"] = tables["loca"][:len(tables["loca"])-4]
		},
		"descending loca": func(tables map[string][]byte) {
			binary.BigEndian.PutUint32(tables["loca"][4:], 16)
			binary.BigEndian.PutUint32(tables["loca"][8:], 0)
		},
		"offset outside glyf": func(tables map[string][]byte) {
			binary.BigEndian.PutUint32(tables["loca"][4:], 0xFFFFFFFF)
		},
	} {
		t.Run(name, func(t *testing.T) {
			tables, version, err := readTables(compositeFont([][]uint16{nil, {2}, nil}), 0)
			if err != nil {
				t.Fatal(err)
			}
			corrupt(tables)
			if OpenSparse(writeSFNT(version, tables), 0) != nil {
				t.Fatal("corrupt loca accepted")
			}
		})
	}
	outside := compositeFont([][]uint16{nil, {2}, nil})
	binary.BigEndian.PutUint32(outside[20:], 0xFFFFFFFF)
	if OpenSparse(outside, 0) != nil {
		t.Fatal("table outside the file accepted")
	}
}

func TestSparseDeclinesOtherOutlineFormats(t *testing.T) {
	for _, tag := range []string{"fvar", "gvar", "CFF ", "CFF2"} {
		t.Run(tag, func(t *testing.T) {
			tables, version, err := readTables(compositeFont([][]uint16{nil, {0}}), 0)
			if err != nil {
				t.Fatal(err)
			}
			tables[tag] = []byte{0}
			if OpenSparse(writeSFNT(version, tables), 0) != nil {
				t.Fatal("ineligible outline format selected")
			}
		})
	}
	for _, signature := range []string{"wOFF", "wOF2"} {
		data := compositeFont([][]uint16{nil, {0}})
		copy(data, signature)
		if OpenSparse(data, 0) != nil {
			t.Errorf("%s selected", signature)
		}
	}
}

func TestSparseChecksOnlyTheCompositesItSubsets(t *testing.T) {
	cycle := compositeFont([][]uint16{nil, nil, {3}, {2}, nil, nil})
	if _, err := Parse(cycle, 0); !errors.Is(err, errCompositeCycle) {
		t.Fatalf("regular parser: %v, want cycle error", err)
	}
	// Glyphs 2 and 3 use each other.
	f := OpenSparse(cycle, 0)
	if f == nil {
		t.Fatal("font with an unused cycle declined")
	}
	if _, err := f.Subset([]uint16{0, 4, 5}, Options{}); err != nil {
		t.Errorf("subset of glyphs outside the cycle: %v", err)
	}
	for _, used := range [][]uint16{{0, 2}, {3}, {0, 4, 3}} {
		if _, err := f.Subset(used, Options{}); err == nil {
			t.Errorf("subset of glyphs %v with a cycle succeeded", used)
		}
	}

	invalid := map[string][][]uint16{
		"out of range": {nil, {65535}, nil},
	}
	deep := make([][]uint16, 12)
	for g := 2; g < len(deep); g++ {
		deep[g] = []uint16{uint16(g - 1)}
	}
	invalid["excessive depth"] = deep
	wide := make([][]uint16, 12)
	for g := 2; g < len(wide); g++ {
		wide[g] = make([]uint16, 32)
		for i := range wide[g] {
			wide[g][i] = uint16(g - 1)
		}
	}
	invalid["excessive expansion"] = wide
	for name, glyphs := range invalid {
		t.Run(name, func(t *testing.T) {
			data := compositeFont(glyphs)
			f := OpenSparse(data, 0)
			if f == nil {
				t.Fatal("declined")
			}
			last := uint16(len(glyphs) - 1)
			if name == "out of range" {
				last = 1
			}
			if _, err := f.Subset([]uint16{0, last}, Options{}); err == nil {
				t.Error("invalid used composite subset")
			}
			if name != "out of range" {
				// Glyphs below the limits are still fine.
				if _, err := f.Subset([]uint16{0, 2}, Options{}); err != nil {
					t.Errorf("valid glyph: %v", err)
				}
			}
		})
	}
	if _, err := Parse(compositeFont(wide), 0); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("regular parser: %v, want an unsupported-composite error", err)
	}
}

func FuzzSparseSubset(f *testing.F) {
	nested := compositeFont([][]uint16{nil, {3, 2}, {3}, nil})
	f.Add(nested, uint8(0), uint16(1))
	f.Add(sparseTestCollection(nested, nested), uint8(1), uint16(2))
	cycle := compositeFont([][]uint16{nil, {2}, {1}})
	f.Add(cycle, uint8(0), uint16(1))
	f.Add(cycle, uint8(0), uint16(0))
	f.Fuzz(func(t *testing.T, data []byte, index uint8, gid uint16) {
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		defer watchExecution(t, timeLimit(fuzzExecLimit))()
		if len(data) > 2<<20 {
			t.Skip()
		}
		sf := OpenSparse(data, int(index))
		if sf == nil || len(sf.offsets) <= 1 {
			return
		}
		glyphs := []uint16{0, gid % uint16(len(sf.offsets)-1)}
		opts := Options{KeepNotdef: true, Hinting: gid%2 == 0}
		got, err := sf.Subset(glyphs, opts)
		if err != nil {
			return // The caller retries this order with the regular parser.
		}
		full, err := Parse(data, int(index))
		if errors.Is(err, errCompositeCycle) {
			// A cycle outside the requested outlines can be discarded.
			if _, err := Parse(got, 0); err != nil {
				t.Fatalf("subset did not discard the unused cycle: %v", err)
			}
			return
		}
		if err != nil {
			t.Fatalf("selective subset succeeded but regular parse failed: %v", err)
		}
		want, err := full.Subset(glyphs, opts)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("selective subset differs from regular subset: %v", err)
		}
	})
}
