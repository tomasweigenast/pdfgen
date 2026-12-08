package fonts

import (
	"encoding/binary"
	"runtime"
	"testing"
)

// TestTableLengthPastEndBounded checks that a table record declaring a
// length far past the end of the font data does not make loading the font
// allocate that length.
func TestTableLengthPastEndBounded(t *testing.T) {
	for _, name := range []string{"testemoji-sbix.ttf", "testfont.otf"} {
		data := readResource(t, name)
		n := int(binary.BigEndian.Uint16(data[4:]))
		for i := range n {
			rec := data[12+16*i:]
			hostile := append([]byte(nil), data...)
			binary.BigEndian.PutUint32(hostile[12+16*i+12:], 0xB0000000)
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			if face, err := NewFace(hostile, 0); err == nil {
				face.GlyphPNG(1)
				face.GlyphCOLR(1)
				face.HasGlyph('a')
			}
			runtime.ReadMemStats(&after)
			if got := after.TotalAlloc - before.TotalAlloc; got > 64<<20 {
				t.Errorf("%s: table %q of length 0xB0000000: loading allocated %d MiB", name, rec[:4], got>>20)
			}
		}
	}
}
