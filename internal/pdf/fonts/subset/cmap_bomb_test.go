package subset

import (
	"encoding/binary"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	tdfont "github.com/tdewolff/font"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// bombCmap returns a cmap of k distinct format 12 subtables, each mapping
// every code point to a glyph of a font of n glyphs, in groups shorter than
// the glyph count as the parser requires: a few hundred kilobytes of cmap
// that name millions of characters. With wrap, the groups map past glyph
// 65535 and wrap around.
func bombCmap(n, k int) []byte {
	be := binary.BigEndian
	var groups [][3]uint32
	step := uint32(n - 2)
	for s := uint32(0); s <= 0x10FFFF; s += step {
		e := min(s+step-1, 0x10FFFF)
		groups = append(groups, [3]uint32{s, e, s % uint32(n-2)})
	}
	sub := be.AppendUint16(nil, 12)
	sub = be.AppendUint16(sub, 0)
	sub = be.AppendUint32(sub, uint32(16+12*len(groups)))
	sub = be.AppendUint32(sub, 0)
	sub = be.AppendUint32(sub, uint32(len(groups)))
	for _, g := range groups {
		sub = be.AppendUint32(sub, g[0])
		sub = be.AppendUint32(sub, g[1])
		sub = be.AppendUint32(sub, g[2])
	}
	out := be.AppendUint16(nil, 0)
	out = be.AppendUint16(out, uint16(k))
	offset := 4 + 8*k
	for i := range k {
		out = be.AppendUint16(out, 3)
		out = be.AppendUint16(out, 10)
		// Distinct offsets: each subtable is its own copy.
		out = be.AppendUint32(out, uint32(offset+i*len(sub)))
	}
	for range k {
		out = append(out, sub...)
	}
	return out
}

// bombFont returns a font of n empty glyphs whose cmap is bombCmap(n, k).
func bombFont(t *testing.T, n, k int) *tdfont.SFNT {
	t.Helper()
	base, err := Parse(must(os.ReadFile(testutil.ResourcePath(t, "caps/testcaps.ttf"))), 0)
	if err != nil {
		t.Fatal(err)
	}
	maxp := slices.Clone(base.sfnt.Tables["maxp"])
	binary.BigEndian.PutUint16(maxp[4:], uint16(n))
	sf, err := cmapCarrier(&tdfont.SFNT{Tables: map[string][]byte{
		"head": base.sfnt.Tables["head"], "hhea": base.sfnt.Tables["hhea"], "maxp": maxp,
	}}, bombCmap(n, k))
	if err != nil {
		t.Fatal(err)
	}
	if got := reflect.ValueOf(sf.Cmap).Elem().FieldByName("Subtables").Len(); got != k {
		t.Fatalf("%d subtables parsed, want %d", got, k)
	}
	return sf
}

// Reducing a cmap costs time in the number of its groups and of the glyphs
// of the subset, not in the number of characters its ranges cover: a cmap
// that names every code point in each of thousands of subtables must not
// take seconds for each subset.
func TestReducedCmapOfAHugeCmapIsFast(t *testing.T) {
	const n = 60000
	sf := bombFont(t, n, 2000)
	start := time.Now()
	if withReducedCmap(sf, []uint16{0, 1, 2, 300, n - 1}) == nil {
		t.Fatal("the reduced cmap was not made")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("reducing the cmap took %s", d)
	}

	// The result is the one of the whole cmap.
	small := bombFont(t, n, 2)
	for _, glyphs := range [][]uint16{{0}, {0, 1}, {0, 3, 59998, n - 1}} {
		if !checkReducedCmap(t, "bomb", small, glyphs) {
			t.Fatalf("%v: the reduced cmap was not used", glyphs)
		}
	}
}
