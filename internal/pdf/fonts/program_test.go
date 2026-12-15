package fonts_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	gtfont "github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts/subset"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	textfonts "github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// programFixture is a face and glyphs to draw with it.
type programFixture struct {
	name  string
	path  string
	index int
	vars  []gtfont.Variation
	// glyphs are drawn; text is drawn when glyphs is empty.
	glyphs []uint16
	text   string
	cff    bool
}

var programFixtures = []programFixture{
	{name: "TrueType", path: "../../harfbuzz/testdata/dejavu.ttf", text: "Ag Bh"},
	{name: "CFF", path: "../../../testdata/resources/testfont.otf", text: "A A", cff: true},
	{name: "CID-keyed CFF", path: "subset/testdata/cid.otf", glyphs: []uint16{3, 1, 6, 7, 5}, cff: true},
	{name: "TTC", path: "../../harfbuzz/testdata/vertical.ttc", index: 1, text: "AB"},
	{name: "variable", path: "subset/testdata/variable.ttf", glyphs: []uint16{1, 2, 3},
		vars: []gtfont.Variation{{Tag: opentype.MustNewTag("wght"), Value: 700}}},
}

func (p programFixture) face(t *testing.T) *textfonts.Face {
	t.Helper()
	data, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	face, err := textfonts.NewFace(data, p.index)
	if err != nil {
		t.Fatal(err)
	}
	if p.vars != nil {
		if !face.IsVariable() {
			t.Fatal("the fixture is not variable")
		}
		face = face.Instance(p.vars)
	}
	return face
}

func (p programFixture) draw(s *stream.Stream, face *textfonts.Face) {
	if p.glyphs == nil {
		drawText(s, face, 12, 1, 11, p.text)
		return
	}
	font := s.AddFont(face)
	s.BeginText()
	s.SetTextMatrix(1, 0, 0, -1, 1, 11)
	s.SetFont(font, 12)
	var els []fonts.TJElement
	for _, gid := range p.glyphs {
		cid := font.CID(gid)
		font.LogicalWidth(cid, 12)
		els = append(els, fonts.TJElement{CID: cid})
	}
	s.ShowGlyphs(els)
	s.EndText()
}

// paths returns the writers that apply to the fixture.
func (p programFixture) paths() []string {
	paths := []string{fonts.PathOwn}
	if harfbuzz.Available() {
		paths = append(paths, fonts.PathHarfBuzz)
	}
	if p.cff {
		paths = append(paths, fonts.PathOutlines)
	} else {
		paths = append(paths, fonts.PathWhole)
	}
	return paths
}

func renderWith(t *testing.T, p programFixture, face *textfonts.Face, path string) (pdf, program []byte, order []uint16) {
	return renderHinted(t, p, face, path, false)
}

func renderHinted(t *testing.T, p programFixture, face *textfonts.Face, path string, hinting bool) (pdf, program []byte, order []uint16) {
	t.Helper()
	r := fonts.NewRegistry(false)
	r.ForcePaths(path)
	opts := fonts.BuildOptions{Compress: true, Hinting: hinting}
	pdf = buildPDF(t, 60, 14, opts, r, func(s *stream.Stream) { p.draw(s, face) })
	f := r.Fonts()[0]
	program, err := f.Program(opts)
	if err != nil {
		t.Fatal(err)
	}
	return pdf, program, f.Order()
}

func TestEveryProgramPathDrawsTheSamePixels(t *testing.T) {
	for _, p := range programFixtures {
		t.Run(p.name, func(t *testing.T) {
			face := p.face(t)
			sourceGlyphs, err := subset.GlyphCount(face.Raw, face.Index)
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range p.paths() {
				t.Run(path, func(t *testing.T) {
					// The whole font keeps its hints: so does the subset it
					// is compared with.
					hinting := path == fonts.PathWhole
					ref, _, _ := renderHinted(t, p, face, fonts.PathOwn, hinting)
					want := testutil.RasterizePDF(t, ref, testutil.PixelZoom)
					if inkPixels(want) == 0 {
						t.Fatal("nothing drawn")
					}
					pdf, program, order := renderHinted(t, p, face, path, hinting)
					validate(t, pdf)
					got := testutil.RasterizePDF(t, pdf, testutil.PixelZoom)
					if !bytes.Equal(got.Pix, want.Pix) {
						t.Errorf("draws %d ink pixels, the own subsetter %d", inkPixels(got), inkPixels(want))
					}
					n, err := subset.GlyphCount(program, 0)
					if err != nil {
						t.Fatal(err)
					}
					if path == fonts.PathWhole {
						if !bytes.Contains(pdf, []byte("/CIDToGIDMap ")) || bytes.Contains(pdf, []byte("/CIDToGIDMap /Identity")) {
							t.Error("the whole font has no CIDToGIDMap stream")
						}
						return
					}
					if n < len(order) || n >= sourceGlyphs {
						t.Errorf("program has %d glyphs: %d used, %d in the font", n, len(order), sourceGlyphs)
					}
					if face.IsVariable() && hasTable(t, program, "fvar") {
						t.Error("the program of an instance is variable")
					}
					if p.cff {
						cids, err := subset.CIDs(program, 0)
						if err != nil {
							t.Fatal(err)
						}
						for gid, cid := range cids {
							if int(cid) != gid {
								t.Fatalf("glyph %d has CID %d", gid, cid)
							}
						}
					}
				})
			}
		})
	}
}

func hasTable(t *testing.T, sfnt []byte, tag string) bool {
	t.Helper()
	if len(sfnt) < 12 {
		t.Fatal("short sfnt")
	}
	n := int(sfnt[4])<<8 | int(sfnt[5])
	for i := 0; i < n && 12+16*i+4 <= len(sfnt); i++ {
		if string(sfnt[12+16*i:12+16*i+4]) == tag {
			return true
		}
	}
	return false
}

func TestHarfBuzzProgramMatchesTheOwnSubsetter(t *testing.T) {
	if !harfbuzz.Available() {
		t.Skip("HarfBuzz needs cgo")
	}
	for _, p := range programFixtures {
		t.Run(p.name, func(t *testing.T) {
			face := p.face(t)
			_, own, _ := renderWith(t, p, face, fonts.PathOwn)
			_, hb, _ := renderWith(t, p, face, fonts.PathHarfBuzz)
			ownAdv, err := subset.Advances(own, 0)
			if err != nil {
				t.Fatal(err)
			}
			hbAdv, err := subset.Advances(hb, 0)
			if err != nil {
				t.Fatal(err)
			}
			for i := range min(len(ownAdv), len(hbAdv)) {
				if ownAdv[i] != hbAdv[i] {
					t.Errorf("glyph %d advance = %d, the own subsetter %d", i, hbAdv[i], ownAdv[i])
				}
			}
		})
	}
}

func TestDefaultPathsOrder(t *testing.T) {
	for _, p := range programFixtures {
		t.Run(p.name, func(t *testing.T) {
			face := p.face(t)
			r := fonts.NewRegistry(false)
			buildPDF(t, 60, 14, fonts.BuildOptions{}, r, func(s *stream.Stream) { p.draw(s, face) })
			got, err := r.Fonts()[0].Program(fonts.BuildOptions{})
			if err != nil {
				t.Fatal(err)
			}
			want := fonts.PathOwn
			if harfbuzz.Available() && !subset.IsCIDKeyed(face.Raw, face.Index) {
				want = fonts.PathHarfBuzz
			}
			if _, forced, _ := renderWith(t, p, face, want); !bytes.Equal(got, forced) {
				t.Errorf("the default program is not the one of %s", want)
			}
		})
	}
}

func TestCFF2IsLeftToTheOwnSubsetter(t *testing.T) {
	if !harfbuzz.Available() {
		t.Skip("HarfBuzz needs cgo")
	}
	p := programFixture{name: "CFF2", path: "subset/testdata/variable.otf", glyphs: []uint16{1, 2}, cff: true}
	face := p.face(t)
	r := fonts.NewRegistry(false)
	r.ForcePaths(fonts.PathHarfBuzz)
	f := r.Add(face)
	for _, g := range p.glyphs {
		f.CID(g)
	}
	if _, err := f.Program(fonts.BuildOptions{}); err == nil {
		t.Error("HarfBuzz wrote a program for CFF2 outlines")
	}
}

func TestMissingGlyphsAreLeftToTheOwnSubsetter(t *testing.T) {
	if !harfbuzz.Available() {
		t.Skip("HarfBuzz needs cgo")
	}
	face := programFixtures[0].face(t)
	r := fonts.NewRegistry(false)
	r.ForcePaths(fonts.PathHarfBuzz)
	f := r.Add(face)
	f.CID(5)
	f.MissingCID('', 500)
	f.MissingCID('', 500)
	f.CID(6)
	if _, err := f.Program(fonts.BuildOptions{}); err == nil {
		t.Error("HarfBuzz wrote a program with several .notdef glyphs")
	}
	r = fonts.NewRegistry(false)
	f = r.Add(face)
	f.CID(5)
	f.MissingCID('', 500)
	f.CID(6)
	program, err := f.Program(fonts.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := subset.GlyphCount(program, 0); n < 4 {
		t.Errorf("program has %d glyphs, want 4 codes", n)
	}
}

// corruptGlyf returns dejavu.ttf with its glyph data overwritten.
func corruptGlyf(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(programFixtures[0].path)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Clone(data)
	n := int(data[4])<<8 | int(data[5])
	for i := 0; i < n; i++ {
		rec := data[12+16*i:]
		if string(rec[:4]) != "glyf" {
			continue
		}
		off := int(rec[8])<<24 | int(rec[9])<<16 | int(rec[10])<<8 | int(rec[11])
		length := int(rec[12])<<24 | int(rec[13])<<16 | int(rec[14])<<8 | int(rec[15])
		for j := off; j < off+length; j++ {
			data[j] = 0xFF
		}
		return data
	}
	t.Fatal("no glyf table")
	return nil
}

func TestCorruptFontFallsBackWithOneWarning(t *testing.T) {
	face, err := textfonts.NewFace(corruptGlyf(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, paths := range [][]string{nil, {fonts.PathHarfBuzz, fonts.PathOwn, fonts.PathWhole}, {fonts.PathOwn, fonts.PathWhole}} {
		t.Run(strings.Join(paths, ","), func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			r := fonts.NewRegistry(false)
			if paths != nil {
				r.ForcePaths(paths...)
			}
			pdf := buildPDF(t, 60, 14, fonts.BuildOptions{}, r, func(s *stream.Stream) {
				drawText(s, face, 12, 1, 11, "Ag")
			})
			if len(pdf) == 0 {
				t.Fatal("no PDF")
			}
			if w := logs.Warnings(); len(w) != 1 {
				t.Errorf("warnings = %q, want one", w)
			}
		})
	}
}

// corruptCFF returns testfont.otf with six bytes of its CFF table, in the
// charstrings of its glyphs, overwritten: the table still parses, but
// neither subsetter can subset it.
func corruptCFF(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(programFixtures[1].path)
	if err != nil {
		t.Fatal(err)
	}
	cff := bytes.Clone(sfntTable(t, data, "CFF "))
	at := len(cff) * 51 / 100
	copy(cff[at:], bytes.Repeat([]byte{0xFF}, 6))
	return withTable(t, data, "CFF ", cff)
}

func TestCorruptCFFFallsBackWithOneWarning(t *testing.T) {
	data := corruptCFF(t)
	face, err := textfonts.NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := subset.Parse(data, 0); err != nil {
		t.Fatalf("the fixture does not parse: %v", err)
	}
	for _, paths := range [][]string{nil, {fonts.PathHarfBuzz, fonts.PathOwn, fonts.PathOutlines}, {fonts.PathOwn, fonts.PathOutlines}} {
		t.Run(strings.Join(paths, ","), func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			r := fonts.NewRegistry(false)
			if paths != nil {
				r.ForcePaths(paths...)
			}
			// Glyph 2 cannot be read; glyph 33 can.
			p := programFixture{glyphs: []uint16{2, 33}}
			pdf := buildPDF(t, 60, 14, fonts.BuildOptions{}, r, func(s *stream.Stream) { p.draw(s, face) })
			validate(t, pdf)
			if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "without hints") {
				t.Errorf("warnings = %q, want one about the outlines", w)
			}
			f := r.Fonts()[0]
			program, err := f.Program(fonts.BuildOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if n, _ := subset.GlyphCount(program, 0); n != len(f.Order()) {
				t.Errorf("program has %d glyphs for %d codes", n, len(f.Order()))
			}
			if inkPixels(testutil.RasterizePDF(t, pdf, testutil.PixelZoom)) == 0 {
				t.Error("nothing drawn")
			}
		})
	}
}

// TestCFFTheOwnSubsetterRejectsIsSubset checks that a CFF font whose table
// the own subsetter does not read is still subset, from its outlines when
// hb-subset does not read it either, and not embedded whole.
func TestCFFTheOwnSubsetterRejectsIsSubset(t *testing.T) {
	data, err := os.ReadFile(programFixtures[1].path)
	if err != nil {
		t.Fatal(err)
	}
	cff := bytes.Clone(sfntTable(t, data, "CFF "))
	copy(cff[len(cff)*30/100:], bytes.Repeat([]byte{0xFF}, 6))
	data = withTable(t, data, "CFF ", cff)
	if _, err := subset.Parse(data, 0); err == nil {
		t.Fatal("the own subsetter reads the fixture")
	}
	face, err := textfonts.NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	logs := testutil.CaptureLogs(t)
	r := fonts.NewRegistry(false)
	pdf := buildPDF(t, 60, 14, fonts.BuildOptions{}, r, func(s *stream.Stream) {
		drawText(s, face, 12, 1, 11, "AAp")
	})
	validate(t, pdf)
	warnings := logs.Warnings()
	f := r.Fonts()[0]
	program, err := f.Program(fonts.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	glyphs, _ := subset.GlyphCount(program, 0)
	all, _ := subset.GlyphCount(data, 0)
	if len(f.Order()) == 0 || glyphs >= all {
		t.Errorf("program has %d of %d glyphs for %d codes", glyphs, all, len(f.Order()))
	}
	if len(warnings) > 1 || len(warnings) == 1 && !strings.Contains(warnings[0], "without hints") {
		t.Errorf("warnings = %q", warnings)
	}
	if inkPixels(testutil.RasterizePDF(t, pdf, testutil.PixelZoom)) == 0 {
		t.Error("nothing drawn")
	}
}

// TestVariableFontNeitherInstancedNorParsedWarnsOnce checks that a variable
// TrueType font whose variations and glyphs the own subsetter cannot read,
// embedded whole, gets one warning.
func TestVariableFontNeitherInstancedNorParsedWarnsOnce(t *testing.T) {
	p := programFixtures[4]
	data, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	gvar := bytes.Clone(sfntTable(t, data, "gvar"))
	for i := 4; i < len(gvar); i++ {
		gvar[i] = 0xFF
	}
	data = addCompositeCycle(t, withTable(t, data, "gvar", gvar))
	if _, err := subset.ParseInstance(data, 0, []subset.Coord{{Tag: "wght", Value: 700}}); !errors.Is(err, subset.ErrVariations) {
		t.Fatalf("instancing the fixture: %v", err)
	}
	if _, err := subset.Parse(data, 0); err == nil {
		t.Fatal("the own subsetter reads the fixture")
	}
	face, err := textfonts.NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	face = face.Instance(p.vars)
	for _, paths := range [][]string{{fonts.PathOwn, fonts.PathWhole}, nil} {
		t.Run(strings.Join(paths, ","), func(t *testing.T) {
			logs := testutil.CaptureLogs(t)
			r := fonts.NewRegistry(false)
			if paths != nil {
				r.ForcePaths(paths...)
			}
			pdf := buildPDF(t, 60, 14, fonts.BuildOptions{}, r, func(s *stream.Stream) { p.draw(s, face) })
			validate(t, pdf)
			w := logs.Warnings()
			if paths == nil && harfbuzz.Available() {
				// hb-subset instances the font.
				if len(w) != 0 {
					t.Errorf("warnings = %q, want none", w)
				}
				return
			}
			if len(w) != 1 {
				t.Errorf("warnings = %q, want one", w)
			}
		})
	}
}

// withCompositeCycle returns dejavu.ttf with a composite glyph that uses
// itself, which the own subsetter rejects.
func withCompositeCycle(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(programFixtures[0].path)
	if err != nil {
		t.Fatal(err)
	}
	return addCompositeCycle(t, data)
}

// addCompositeCycle returns the sfnt data with its last outline glyph that
// the tests do not draw turned into a composite glyph that uses itself.
// The regular parser, which checks every glyph, sees the cycle; the
// subsetters only see it when the glyph is used.
func addCompositeCycle(t *testing.T, data []byte) []byte {
	t.Helper()
	return addCompositeCycleAt(t, data, -1)
}

// addCompositeCycleAt does the same for glyph only, or for the last glyph
// the tests do not draw when glyph is negative.
func addCompositeCycleAt(t *testing.T, data []byte, glyph int) []byte {
	t.Helper()
	long := binary.BigEndian.Uint16(sfntTable(t, data, "head")[50:]) == 1
	loca := sfntTable(t, data, "loca")
	glyf := bytes.Clone(sfntTable(t, data, "glyf"))
	offset := func(g int) int {
		if long {
			return int(binary.BigEndian.Uint32(loca[4*g:]))
		}
		return 2 * int(binary.BigEndian.Uint16(loca[2*g:]))
	}
	count := len(loca)/2 - 1
	if long {
		count = len(loca)/4 - 1
	}
	drawn := map[int]bool{0: true, 1: true, 2: true, 3: true, 36: true, 37: true}
	for g := count - 1; g > 0; g-- {
		start, end := offset(g), offset(g+1)
		if glyph >= 0 && g != glyph || glyph < 0 && drawn[g] || end-start < 16 {
			continue
		}
		// numberOfContours -1, the bounding box kept, then one component:
		// flags 0 (byte arguments), glyph g, arguments 0, 0.
		binary.BigEndian.PutUint16(glyf[start:], 0xFFFF)
		binary.BigEndian.PutUint16(glyf[start+10:], 0)
		binary.BigEndian.PutUint16(glyf[start+12:], uint16(g))
		binary.BigEndian.PutUint16(glyf[start+14:], 0)
		return withTable(t, data, "glyf", glyf)
	}
	t.Fatal("no glyph to turn into a composite")
	return nil
}

// sfntTable returns the table tag of the sfnt data.
func sfntTable(t *testing.T, data []byte, tag string) []byte {
	t.Helper()
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := range n {
		rec := data[12+16*i:]
		if string(rec[:4]) == tag {
			off, length := binary.BigEndian.Uint32(rec[8:]), binary.BigEndian.Uint32(rec[12:])
			return data[off : off+length]
		}
	}
	t.Fatalf("no %q table", tag)
	return nil
}

// withTable returns the sfnt data with table tag replaced by table.
func withTable(t *testing.T, data []byte, tag string, table []byte) []byte {
	t.Helper()
	tables := map[string][]byte{}
	var tags []string
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := range n {
		rec := data[12+16*i:]
		off, length := binary.BigEndian.Uint32(rec[8:]), binary.BigEndian.Uint32(rec[12:])
		tables[string(rec[:4])] = data[off : off+length]
		tags = append(tags, string(rec[:4]))
	}
	if _, ok := tables[tag]; !ok {
		t.Fatalf("no %q table", tag)
	}
	tables[tag] = table

	sort.Strings(tags)
	font := make([]byte, 12+16*len(tags))
	copy(font, data[:12])
	for i, tag := range tags {
		rec := font[12+16*i:]
		copy(rec, tag)
		binary.BigEndian.PutUint32(rec[8:], uint32(len(font)))
		binary.BigEndian.PutUint32(rec[12:], uint32(len(tables[tag])))
		font = append(font, tables[tag]...)
		for len(font)%4 != 0 {
			font = append(font, 0)
		}
	}
	return font
}

// TestMalformedCmapIsReadInBoundedTime checks that a format 12 group of
// about two billion codes, most of them past the last Unicode character,
// does not stall the subset program.
func TestMalformedCmapIsReadInBoundedTime(t *testing.T) {
	data, err := os.ReadFile(programFixtures[0].path)
	if err != nil {
		t.Fatal(err)
	}
	cmap := binary.BigEndian.AppendUint16(nil, 0)
	cmap = binary.BigEndian.AppendUint16(cmap, 1)
	cmap = append(cmap, 0, 3, 0, 10, 0, 0, 0, 12) // Windows UCS-4
	cmap = binary.BigEndian.AppendUint16(cmap, 12)
	cmap = binary.BigEndian.AppendUint16(cmap, 0)
	cmap = binary.BigEndian.AppendUint32(cmap, 16+12)
	cmap = binary.BigEndian.AppendUint32(cmap, 0)
	cmap = binary.BigEndian.AppendUint32(cmap, 1)
	cmap = binary.BigEndian.AppendUint32(cmap, 0x41)       // first code
	cmap = binary.BigEndian.AppendUint32(cmap, 0x7FFFFFFF) // last code
	cmap = binary.BigEndian.AppendUint32(cmap, 36)         // first glyph
	face, err := textfonts.NewFace(withTable(t, data, "cmap", cmap), 0)
	if err != nil {
		t.Fatal(err)
	}
	p := programFixture{glyphs: []uint16{36, 37}}
	for _, path := range []string{fonts.PathHarfBuzz, fonts.PathOwn, fonts.PathWhole} {
		if path == fonts.PathHarfBuzz && !harfbuzz.Available() {
			continue
		}
		t.Run(path, func(t *testing.T) {
			start := time.Now()
			r := fonts.NewRegistry(false)
			r.ForcePaths(path, fonts.PathWhole)
			buildPDF(t, 60, 14, fonts.BuildOptions{}, r, func(s *stream.Stream) { p.draw(s, face) })
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("the PDF took %v", d)
			}
		})
	}
}

// TestTrueTypeUsedCompositeCycleFallsBack checks that a cycle in a glyph the
// text draws does not stop the PDF: the font is subset by another writer or
// embedded whole.
func TestTrueTypeUsedCompositeCycleFallsBack(t *testing.T) {
	data, err := os.ReadFile(programFixtures[0].path)
	if err != nil {
		t.Fatal(err)
	}
	data = addCompositeCycleAt(t, data, 27)
	if _, err := subset.Parse(data, 0); err == nil {
		t.Fatal("the own subsetter reads the fixture")
	}
	face, err := textfonts.NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := fonts.NewRegistry(false)
	r.ForcePaths(fonts.PathOwn, fonts.PathWhole)
	pdf := buildPDF(t, 60, 14, fonts.BuildOptions{}, r, func(s *stream.Stream) {
		drawText(s, face, 12, 1, 11, "Ag Bh")
	})
	program, err := r.Fonts()[0].Program(fonts.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	glyphs, _ := subset.GlyphCount(program, 0)
	all, _ := subset.GlyphCount(data, 0)
	if glyphs != all {
		t.Errorf("order %v: program has %d of %d glyphs, want the whole font", r.Fonts()[0].Order(), glyphs, all)
	}
	validate(t, pdf)
}

func TestTrueTypeUnusedCompositeCycleIsSubset(t *testing.T) {
	data := withCompositeCycle(t)
	if _, err := subset.Parse(data, 0); err == nil {
		t.Fatal("the own subsetter reads the fixture")
	}
	face, err := textfonts.NewFace(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	logs := testutil.CaptureLogs(t)
	r := fonts.NewRegistry(false)
	pdf := buildPDF(t, 60, 14, fonts.BuildOptions{}, r, func(s *stream.Stream) {
		drawText(s, face, 12, 1, 11, "Ag Bh")
	})
	warnings := logs.Warnings()
	program, err := r.Fonts()[0].Program(fonts.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	glyphs, _ := subset.GlyphCount(program, 0)
	all, _ := subset.GlyphCount(data, 0)
	// The cycle is in a glyph the text does not use, so the subset leaves it out.
	if glyphs >= all || len(warnings) != 0 {
		t.Errorf("program has %d of %d glyphs, warnings %q", glyphs, all, warnings)
	}

	// It draws what the font without the subtable draws.
	want := buildPDF(t, 60, 14, fonts.BuildOptions{}, fonts.NewRegistry(false), func(s *stream.Stream) {
		drawText(s, programFixtures[0].face(t), 12, 1, 11, "Ag Bh")
	})
	got := testutil.RasterizePDF(t, pdf, testutil.PixelZoom)
	if harfbuzz.Available() && !bytes.Equal(got.Pix, testutil.RasterizePDF(t, want, testutil.PixelZoom).Pix) {
		t.Error("the subset draws differently")
	}
	if inkPixels(got) == 0 {
		t.Error("nothing drawn")
	}
}
