package fonts

import (
	"bytes"
	"encoding/binary"
	"os"
	"runtime"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func testBitmapTables(t testing.TB) (eblc, ebdt []byte) {
	t.Helper()
	data, err := os.ReadFile(testutil.ResourcePath(t, "testfont.otb"))
	if err != nil {
		t.Fatal(err)
	}
	loaders, err := opentype.NewLoaders(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if eblc, err = loaders[0].RawTable(tagEBLC); err != nil {
		t.Fatal(err)
	}
	if ebdt, err = loaders[0].RawTable(tagEBDT); err != nil {
		t.Fatal(err)
	}
	return eblc, ebdt
}

func TestBitmapStrikeOfTheTestFont(t *testing.T) {
	eblc, ebdt := testBitmapTables(t)
	strike, err := parseBitmapStrike(nil, eblc, ebdt, "test")
	if err != nil {
		t.Fatal(err)
	}
	g := strike.glyphs[3]
	if g == nil || g.format != 2 || g.width != 2 || g.height != 3 || g.advance != 4 || g.x != 1 || g.y != 0 {
		t.Fatalf("glyph 3 = %+v", g)
	}
	if got := g.bitmap(); !bytes.Equal(got, []byte{0xc0, 0xc0, 0xc0}) {
		t.Errorf("bitmap of glyph 3 = %x", got)
	}
}

func TestCompositeBitmapGlyphs(t *testing.T) {
	part := &bitmapGlyph{format: 1, width: 2, height: 2, stride: 1, data: []byte{0xc0, 0xc0}}
	// Two components: the part at the origin, and shifted by 3 pixels and 1 row.
	composite := &bitmapGlyph{
		format: 9, width: 6, height: 3, stride: 1,
		data: []byte{0, 2, 0, 1, 0, 0, 0, 1, 3, 1},
	}
	nested := &bitmapGlyph{format: 9, width: 2, height: 2, stride: 1, data: []byte{0, 1, 0, 3, 0, 0}}
	strike := &bitmapStrike{glyphs: map[uint16]*bitmapGlyph{1: part, 2: composite, 3: nested}}
	want := []byte{0xc0, 0xd8, 0x18}
	if got := strike.compose(composite, "test"); !bytes.Equal(got, want) {
		t.Errorf("composite = %08b, want %08b", got, want)
	}
	// A component that is composite itself, or unknown, draws nothing.
	nested = &bitmapGlyph{format: 9, width: 2, height: 2, stride: 1, data: []byte{0, 2, 0, 3, 0, 0, 0, 9, 0, 0}}
	strike.glyphs[3] = nested
	if got := strike.compose(nested, "test"); !bytes.Equal(got, []byte{0, 0}) {
		t.Errorf("composite of unusable parts = %x", got)
	}
}

func TestBitAlignedBitmapsArePaddedToBytes(t *testing.T) {
	// 3x3 pixels, one bit each: 101 010 101.
	g := &bitmapGlyph{format: 5, width: 3, height: 3, stride: 1, data: []byte{0xaa, 0x80}}
	if got, want := g.bitmap(), []byte{0xa0, 0x40, 0xa0}; !bytes.Equal(got, want) {
		t.Errorf("bitmap = %x, want %x", got, want)
	}
	// Missing data reads as blank pixels.
	g.data = g.data[:1]
	if got, want := g.bitmap(), []byte{0xa0, 0x40, 0x80}; !bytes.Equal(got, want) {
		t.Errorf("short bitmap = %x, want %x", got, want)
	}
}

func TestBitmapTablesWithHugeCountsAreBounded(t *testing.T) {
	eblc, ebdt := testBitmapTables(t)
	eblc = append([]byte(nil), eblc...)
	// Claim millions of index subtables and a glyph range over everything.
	binary.BigEndian.PutUint32(eblc[16:], 1<<31)
	binary.BigEndian.PutUint16(eblc[arrayOffset(eblc)+2:], 0xffff)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	strike, err := parseBitmapStrike(nil, eblc, ebdt, "test")
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if len(strike.glyphs) > 1<<16 {
		t.Errorf("%d glyphs", len(strike.glyphs))
	}
	if grown := after.TotalAlloc - before.TotalAlloc; grown > 256<<20 {
		t.Errorf("reading allocated %d MiB", grown>>20)
	}
}

func arrayOffset(eblc []byte) int { return int(binary.BigEndian.Uint32(eblc[8:])) }

func FuzzBitmapTables(f *testing.F) {
	eblc, ebdt := testBitmapTables(f)
	f.Add(eblc, ebdt)
	f.Fuzz(func(t *testing.T, eblc, ebdt []byte) {
		strike, err := parseBitmapStrike(nil, eblc, ebdt, "fuzz")
		if err != nil {
			return
		}
		var allocated int
		for _, gid := range strike.order {
			g := strike.glyphs[gid]
			bitmap := g.bitmap()
			if bitmap == nil {
				bitmap = strike.compose(g, "fuzz")
			}
			// The image of a Type 3 glyph has as many bytes as its width
			// and height say, or none when there are no pixels to draw.
			if want := g.height * g.stride; len(bitmap) != want && len(bitmap) != 0 {
				t.Fatalf("glyph %d: %d bytes of image, want %d", gid, len(bitmap), want)
			}
			allocated += len(bitmap)
		}
		if allocated > 1<<30 {
			t.Fatalf("decoded %d bytes of bitmaps from %d bytes of tables", allocated, len(eblc)+len(ebdt))
		}
	})
}

func TestOverlappingRangesWithoutMetricsDoNotHideOthers(t *testing.T) {
	ranges := []indexRange{
		{first: 0, last: 10},
		{first: 3, last: 4, metrics: &glyphMetrics{height: 2, width: 2, advance: 2, bearingY: 2}},
	}
	g := &bitmapGlyph{format: 5}
	if !g.setMetrics([]byte{0xc0}, 3, ranges) || g.height != 2 || g.width != 2 {
		t.Errorf("glyph = %+v", g)
	}
	if g.setMetrics([]byte{0xc0}, 7, ranges) {
		t.Error("glyph 7 has no metrics")
	}
}

func TestFormat5GlyphsAdvanceByTheirWidth(t *testing.T) {
	ranges := []indexRange{{first: 0, last: 9, metrics: &glyphMetrics{height: 2, width: 3, advance: 7, bearingX: 1, bearingY: 2}}}
	g := &bitmapGlyph{format: 5}
	if !g.setMetrics([]byte{0xa8}, 4, ranges) || g.advance != 3 || g.x != 1 || g.y != 0 {
		t.Errorf("glyph = %+v", g)
	}
}

func TestCompositeGlyphsAreBounded(t *testing.T) {
	sub := &bitmapGlyph{format: 1, width: 255, height: 255, stride: 32, data: bytes.Repeat([]byte{0xff}, 255*32)}
	// 255 copies of the part, over and over in many glyphs.
	data := []byte{0, 255}
	for i := 0; i < 255; i++ {
		data = append(data, 0, 1, 0, 0)
	}
	composite := &bitmapGlyph{format: 9, width: 255, height: 255, stride: 32, data: data}
	strike := &bitmapStrike{glyphs: map[uint16]*bitmapGlyph{1: sub, 2: composite}}
	for i := 0; i < 1000; i++ {
		strike.compose(composite, "test")
	}
	if strike.spent > composeBudget {
		t.Errorf("composite glyphs visited %d pixels", strike.spent)
	}
}
