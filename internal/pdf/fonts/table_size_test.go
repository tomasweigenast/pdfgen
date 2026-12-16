package fonts

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// The directory of a font states the length of each table. A table that is
// longer than the file must fail without a buffer of that length being
// allocated for it.
func TestTableLongerThanTheFileDoesNotAllocateItsLength(t *testing.T) {
	var font []byte
	font = binary.BigEndian.AppendUint32(font, 0x00010000)
	font = binary.BigEndian.AppendUint16(font, 1) // numTables
	font = append(font, make([]byte, 6)...)
	font = append(font, "EBLC"...)
	font = binary.BigEndian.AppendUint32(font, 0)
	font = binary.BigEndian.AppendUint32(font, 28)
	font = binary.BigEndian.AppendUint32(font, 1<<30)
	font = append(font, make([]byte, 16)...)

	ld, err := opentype.NewLoader(bytes.NewReader(font))
	if err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err = ld.RawTable(tagEBLC)
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("a table past the end of the file was read")
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > 16<<20 {
		t.Fatalf("reading the table allocated %d MiB", n>>20)
	}
}
