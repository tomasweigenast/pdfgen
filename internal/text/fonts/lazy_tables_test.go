package fonts

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/cff"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"
)

type fontReadRecorder struct {
	*bytes.Reader
	offsets []int64
}

func (r *fontReadRecorder) ReadAt(p []byte, off int64) (int, error) {
	r.offsets = append(r.offsets, off)
	return r.Reader.ReadAt(p, off)
}

func TestFontValidationReadsOnlyRequiredTables(t *testing.T) {
	raw := readResource(t, "caps/testcaps.ttf")
	for _, tag := range []string{"", "cmap", "head", "maxp"} {
		name := tag
		if name == "" {
			name = "valid"
		}
		t.Run(name, func(t *testing.T) {
			data := raw
			if tag != "" {
				data = bytes.Clone(raw)
				for i := range int(be.Uint16(data[4:])) {
					record := data[12+16*i:]
					if string(record[:4]) == tag {
						copy(record, "zzzz")
						break
					}
				}
			}
			reader := &fontReadRecorder{Reader: bytes.NewReader(data)}
			ld, err := opentype.NewLoader(reader)
			if err != nil {
				t.Fatal(err)
			}
			err = font.ValidateFont(ld)
			offsets := reader.offsets
			reader.offsets = nil
			_, eagerErr := font.NewFont(ld)
			if (err == nil) != (eagerErr == nil) || (err == nil) != (tag == "") {
				t.Fatalf("validation returned %v, full load returned %v", err, eagerErr)
			}
			if len(offsets) == 0 {
				t.Fatal("validation did not read any tables")
			}
			for _, off := range offsets {
				allowed := false
				for _, required := range []string{"OS/2", "cmap", "head", "maxp", "hhea"} {
					start, _ := sfntTableRange(t, raw, required)
					allowed = allowed || off == int64(start)
				}
				// The metrics tables and their header are only probed for readability, one
				// byte at their end, never decoded.
				for _, probed := range []string{"hhea", "hmtx"} {
					start, length := sfntTableRange(t, raw, probed)
					allowed = allowed || off == int64(start+length-1)
				}
				if !allowed {
					t.Errorf("validation read an optional table at offset %d", off)
				}
			}
		})
	}
}

func TestLazyMorxLigaturesMatchEager(t *testing.T) {
	// A chain with one ligature subtable and an unused state entry. The
	// ligature list includes a zero ID and the largest possible glyph ID.
	raw := make([]byte, 36+42+8)
	be.PutUint16(raw, 2)
	be.PutUint32(raw[4:], 1)
	be.PutUint32(raw[8:], 1)
	be.PutUint32(raw[12:], uint32(len(raw)-8))
	be.PutUint32(raw[20:], 1)
	be.PutUint32(raw[24:], uint32(len(raw)-24))
	raw[31] = 2
	be.PutUint32(raw[32:], 1)
	subtable := raw[36:]
	be.PutUint32(subtable, 4)
	be.PutUint32(subtable[8:], 28)
	be.PutUint32(subtable[12:], 36)
	for _, off := range []int{16, 20, 24} {
		be.PutUint32(subtable[off:], 42)
	}
	for i, gid := range []uint16{7, 0, 1, 0xffff} {
		be.PutUint16(subtable[42+2*i:], gid)
	}

	eager, _, err := tables.ParseMorx(raw, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := eager.Chains[0].Subtables[0].Data.(tables.MorxSubtableLigature).Ligatures
	lazy, _, err := tables.ParseMorxLazy(raw, 10)
	if err != nil {
		t.Fatal(err)
	}
	got := lazy.Chains[0].Subtables[0].Data.(tables.MorxSubtableLigature).LigatureList()
	for i, gid := range want {
		if actual, ok := got.Lookup(i); !ok || actual != gid {
			t.Errorf("ligature %d = %d, present %t; want %d", i, actual, ok, gid)
		}
	}
	for _, i := range []int{-1, len(want)} {
		if _, ok := got.Lookup(i); ok {
			t.Errorf("out-of-range ligature %d was found", i)
		}
	}
}

func TestLazyCFFOutlinesMatchEager(t *testing.T) {
	for _, tc := range []struct{ file, tag string }{
		{"testfont.otf", "CFF "},
		{"vertical/vertcff.otf", "CFF "},
		{"../../internal/pdf/fonts/subset/testdata/cid.otf", "CFF "},
		{"../../internal/pdf/fonts/subset/testdata/variable.otf", "CFF2"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			face := bitmapTestFace(t, readResource(t, tc.file))
			raw := fontTable(t, face, tc.tag)
			if tc.tag == "CFF " {
				eager, err := cff.Parse(raw)
				if err != nil {
					t.Fatal(err)
				}
				if eager.NumGlyphs() != numGlyphs(t, face) {
					t.Fatal("unexpected glyph count")
				}
				for i := range eager.NumGlyphs() {
					segments, _, err := eager.LoadGlyph(uint16(i))
					checkCFFOutline(t, face.GoText, i, segments, err)
				}
			} else {
				eager, err := cff.ParseCFF2(raw)
				if err != nil {
					t.Fatal(err)
				}
				if eager.NumGlyphs() != numGlyphs(t, face) {
					t.Fatal("unexpected glyph count")
				}
				axis := face.Axes()[0]
				instance := face.Instance([]font.Variation{{Tag: axis.Tag, Value: axis.Max}})
				for _, goText := range []*font.Face{face.GoText, instance.GoText} {
					for i := range eager.NumGlyphs() {
						segments, _, err := eager.LoadGlyph(uint16(i), goText.Coords())
						checkCFFOutline(t, goText, i, segments, err)
					}
				}
			}
		})
	}
}

func checkCFFOutline(t *testing.T, face *font.Face, i int, want []opentype.Segment, err error) {
	t.Helper()
	got, ok := face.GlyphDataOutline(font.GID(i))
	if ok != (err == nil) || !reflect.DeepEqual(got.Segments, want) {
		t.Errorf("glyph %d: got %d segments, present %t; want %d segments, error %v", i, len(got.Segments), ok, len(want), err)
	}
}

func fontTable(t *testing.T, face *Face, tag string) []byte {
	t.Helper()
	b, err := face.loader.RawTable(opentype.MustNewTag(tag))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLazyGlyphMetricsMatchEager(t *testing.T) {
	for _, file := range []string{"caps/testcaps.ttf", "vertical/verttt.ttf", "vertical/vertcff.otf"} {
		t.Run(file, func(t *testing.T) {
			face := bitmapTestFace(t, readResource(t, file))
			count := numGlyphs(t, face)
			for _, tags := range []struct{ header, metrics string }{{"hhea", "hmtx"}, {"vhea", "vmtx"}} {
				vertical := tags.metrics == "vmtx"
				if !face.loader.HasTable(opentype.MustNewTag(tags.metrics)) {
					continue
				}
				header, _, err := tables.ParseHhea(fontTable(t, face, tags.header))
				if err != nil {
					t.Fatal(err)
				}
				long := int(header.NumOfLongMetrics)
				mtx, _, err := tables.ParseHmtx(fontTable(t, face, tags.metrics), long, count-long)
				if err != nil {
					t.Fatal(err)
				}
				for i := 0; i <= count; i++ {
					want := float32(mtx.Advance(uint16(i)))
					got := face.GoText.HorizontalAdvance(font.GID(i))
					if vertical {
						got = -face.GoText.VerticalAdvance(font.GID(i))
					}
					if got != want {
						t.Errorf("%s: glyph %d advance = %v; want %v", tags.metrics, i, got, want)
					}
					if !vertical && i < count && !face.IsCFF {
						extents, ok := face.GoText.GlyphExtents(font.GID(i))
						if bearing := float32(mtx.SideBearing(uint16(i))); !ok || extents.XBearing != bearing {
							t.Errorf("glyph %d bearing = %v, present %t; want %v", i, extents.XBearing, ok, bearing)
						}
					}
				}
			}
		})
	}
}

func TestColorAndCmapAnswersMatchTableParsers(t *testing.T) {
	for _, file := range []string{"testemoji-sbix.ttf", "testemoji-colr.ttf", "colr-deep-paints-limit.ttf"} {
		t.Run(file, func(t *testing.T) {
			face := bitmapTestFace(t, readResource(t, file))
			cm, _, err := tables.ParseCmap(fontTable(t, face, "cmap"))
			if err != nil {
				t.Fatal(err)
			}
			os2Raw, _ := face.loader.RawTable(opentype.MustNewTag("OS/2"))
			os2, _, _ := tables.ParseOs2(os2Raw)
			eager, _, err := font.ProcessCmap(cm, os2.FontPage())
			if err != nil {
				t.Fatal(err)
			}
			for it := eager.Iter(); it.Next(); {
				r, _ := it.Char()
				want, found := eager.Lookup(r)
				if got, ok := face.GoText.NominalGlyph(r); got != want || ok != found {
					t.Errorf("%U: glyph %d, present %t; want %d, present %t", r, got, ok, want, found)
				}
			}

			count := numGlyphs(t, face)
			if file == "testemoji-sbix.ttf" {
				checkEagerSbix(t, face, count)
				return
			}
			colr, err := tables.ParseCOLR(fontTable(t, face, "COLR"))
			if err != nil {
				t.Fatal(err)
			}
			for i := range count {
				want, found := colr.Search(uint16(i))
				got, ok := face.GoText.GlyphDataColor(font.GID(i))
				if ok != found || ok && !reflect.DeepEqual(got.Paint, want) {
					t.Errorf("glyph %d COLR paint = %v, present %t; want %v, present %t", i, got, ok, want, found)
				}
			}
		})
	}
}

func checkEagerSbix(t *testing.T, face *Face, count int) {
	t.Helper()
	eager, _, err := tables.ParseSbix(fontTable(t, face, "sbix"), count)
	if err != nil {
		t.Fatal(err)
	}
	for _, strike := range eager.Strikes {
		face.GoText.SetPpem(strike.Ppem, strike.Ppem)
		for i, want := range strike.GlyphDatas {
			for depth := 0; want.GraphicType == opentype.MustNewTag("dupe") && depth < 9; depth++ {
				want = strike.GlyphDatas[binary.BigEndian.Uint16(want.Data)]
			}
			got, ok := face.GoText.GlyphDataBitmap(font.GID(i))
			present := want.GraphicType == opentype.MustNewTag("png ")
			if ok != present || ok && !bytes.Equal(got.Data, want.Data) {
				t.Errorf("glyph %d at %d ppem: %d bytes, present %t; want %d bytes, present %t",
					i, strike.Ppem, len(got.Data), ok, len(want.Data), present)
			}
		}
	}
}

func TestCBDTBitmapsMatchEager(t *testing.T) {
	raw := readResource(t, "testemoji-cbdt.ttf")
	lazy := bitmapTestFace(t, raw)
	// The EBDT reader eagerly decodes the same PNG bitmap formats. Changing
	// only the directory tags gives it the exact same strike and glyph data.
	data := bytes.Clone(raw)
	for i := range int(be.Uint16(data[4:])) {
		record := data[12+16*i:][:4]
		switch string(record) {
		case "CBLC", "CBDT":
			record[0] = 'E'
		}
	}
	eager := bitmapTestFace(t, data)
	for i := range numGlyphs(t, lazy) {
		want, found := eager.GoText.GlyphDataBitmap(font.GID(i))
		got, ok := lazy.GoText.GlyphDataBitmap(font.GID(i))
		if ok != found || ok && !reflect.DeepEqual(got, want) {
			t.Errorf("glyph %d bitmap: got %dx%d, present %t; want %dx%d, present %t",
				i, got.Width, got.Height, ok, want.Width, want.Height, found)
		}
	}
}

func TestCmap4SharedGlyphArray(t *testing.T) {
	// All segments point at the same four glyph IDs. They cover different
	// characters and use a delta that wraps glyph 1 back to glyph zero.
	const count = 128
	format := tables.CmapSubtable4{
		StartCode:      make([]uint16, count),
		EndCode:        make([]uint16, count),
		IdDelta:        make([]uint16, count),
		IdRangeOffsets: make([]uint16, count),
		GlyphIDArray:   []byte{0, 1, 0, 0, 0, 2, 0, 3},
	}
	for i := range count {
		format.StartCode[i] = uint16(0x100 + 4*i)
		format.EndCode[i] = format.StartCode[i] + 3
		format.IdDelta[i] = 0xffff
		format.IdRangeOffsets[i] = uint16(2 * (count - i))
	}
	cm := tables.Cmap{Records: []tables.EncodingRecord{{
		PlatformID: tables.PlatformMicrosoft, EncodingID: tables.PEMicrosoftUnicodeCs, Subtable: format,
	}}}
	var got font.Cmap
	allocs := testing.AllocsPerRun(5, func() {
		var err error
		got, _, err = font.ProcessCmap(cm, tables.FPNone)
		if err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 10 {
		t.Errorf("cmap processing allocated %.0f times for %d segments; want at most 10", allocs, count)
	}
	// The lookup must survive buffer reuse by the font scanner.
	clear(format.GlyphIDArray)
	it := got.Iter()
	for i := range 4 * count {
		r := rune(0x100 + i)
		want := []font.GID{0, 0, 1, 2}[i%4]
		if gid, ok := got.Lookup(r); gid != want || ok != (want != 0) {
			t.Errorf("%U: got %d, present %t; want %d", r, gid, ok, want)
		}
		if !it.Next() {
			t.Fatalf("iterator ended at %U", r)
		}
		if char, gid := it.Char(); char != r || gid != want {
			t.Errorf("iterator got %U and %d; want %U and %d", char, gid, r, want)
		}
	}
	if it.Next() {
		t.Fatal("iterator has extra entries")
	}
}
