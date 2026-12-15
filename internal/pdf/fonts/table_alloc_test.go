package fonts

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"runtime"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// sfntWithTable returns an OpenType file holding one table, tag EBLC, that
// declares length bytes and holds none.
func sfntWithTable(length uint32) []byte {
	var b bytes.Buffer
	be := func(v ...uint32) {
		for _, x := range v {
			b.Write(binary.BigEndian.AppendUint32(nil, x))
		}
	}
	be(0x00010000)
	b.Write([]byte{0, 1, 0, 16, 0, 0, 0, 0}) // numTables, searchRange, entrySelector, rangeShift
	b.WriteString("EBLC")
	be(0, 12+16, length)
	return b.Bytes()
}

// woffWithTable returns a WOFF file holding one table, tag EBLC, whose
// compressed data is stream and whose declared size is origLength.
func woffWithTable(stream []byte, origLength uint32) []byte {
	const headerSize, entrySize = 44, 20
	var b bytes.Buffer
	be := func(v ...uint32) {
		for _, x := range v {
			b.Write(binary.BigEndian.AppendUint32(nil, x))
		}
	}
	total := uint32(headerSize + entrySize + len(stream))
	b.WriteString("wOFF")
	be(0x00010000, total)
	b.Write([]byte{0, 1, 0, 0}) // numTables, reserved
	be(12+16+origLength, 0x00010000, 0, 0, 0, 0, 0)
	b.WriteString("EBLC")
	be(headerSize+entrySize, uint32(len(stream)), origLength, 0)
	b.Write(stream)
	return b.Bytes()
}

// A table is read into memory that grows with the data the file holds, not
// with the size that the file declares.
func TestTableAllocatesWhatTheFileHolds(t *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write([]byte("abc"))
	w.Close()
	padded := append(z.Bytes(), make([]byte, 64<<10)...)
	for name, data := range map[string][]byte{
		"beyond the deflate ratio": woffWithTable(z.Bytes(), 1<<30),
		"short stream":             woffWithTable(padded, uint32(len(padded))*1000),
		"past the end of the file": sfntWithTable(1 << 30),
	} {
		t.Run(name, func(t *testing.T) {
			ld, err := opentype.NewLoader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if ld.TableReadable(opentype.MustNewTag("EBLC")) {
				t.Error("table is readable")
			}
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err = ld.RawTable(opentype.MustNewTag("EBLC"))
			runtime.ReadMemStats(&after)
			if err == nil {
				t.Error("reading the table succeeded")
			}
			if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
				t.Errorf("reading the table allocated %d KiB", n>>10)
			}
		})
	}
}
