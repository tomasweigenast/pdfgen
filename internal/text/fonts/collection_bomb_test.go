package fonts

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"testing"
)

// sharedDirectoryCollection is a collection of faces faces whose offsets
// all point to one table directory of tables entries.
func sharedDirectoryCollection(faces, tables int) []byte {
	dir := 12 + 4*faces
	b := make([]byte, dir+12+16*tables)
	copy(b, "ttcf")
	binary.BigEndian.PutUint32(b[4:], 0x00010000)
	binary.BigEndian.PutUint32(b[8:], uint32(faces))
	for i := range faces {
		binary.BigEndian.PutUint32(b[12+4*i:], uint32(dir))
	}
	binary.BigEndian.PutUint32(b[dir:], 0x00010000)
	binary.BigEndian.PutUint16(b[dir+4:], uint16(tables))
	for i := range tables {
		rec := b[dir+12+16*i:]
		copy(rec, fmt.Sprintf("%04x", i))
		binary.BigEndian.PutUint32(rec[8:], 0)
		binary.BigEndian.PutUint32(rec[12:], 4)
	}
	return b
}

// TestCollectionDirectoriesBounded checks that a small collection whose
// faces share one huge table directory is not parsed once per face.
func TestCollectionDirectoriesBounded(t *testing.T) {
	data := sharedDirectoryCollection(2048, 65535)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	NewFace(data, 0)
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > 256<<20 {
		t.Errorf("NewFace allocated %d MiB for a %d KiB collection", got>>20, len(data)>>10)
	}
}
