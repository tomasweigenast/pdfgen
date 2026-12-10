package subset

import (
	"encoding/binary"
	"testing"
	"time"
)

// TestHVARWorkIsBounded checks that an HVAR table whose glyphs all select one
// delta set of many regions costs the work of one delta set, not of one per
// glyph: 65535 glyphs times 65535 regions would be billions of operations
// from a table of 200 kB.
func TestHVARWorkIsBounded(t *testing.T) {
	data := readTestFont(t, "variable.otf")
	tables, version, err := readTables(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	axes, err := parseDesignSpace(tables, nil)
	if err != nil {
		t.Fatal(err)
	}
	const regions = 0xFFFF
	// Item variation store: one region, and one delta set of 65535 byte
	// deltas that all refer to it.
	regionList := binary.BigEndian.AppendUint16(nil, uint16(len(axes)))
	regionList = binary.BigEndian.AppendUint16(regionList, 1)
	for range axes {
		regionList = append(regionList, 0, 0, 0x40, 0, 0x40, 0) // 0, 1, 1
	}
	itemData := []byte{0, 1, 0, 0}
	itemData = binary.BigEndian.AppendUint16(itemData, regions)
	itemData = append(itemData, make([]byte, 2*regions)...)
	for range regions {
		itemData = append(itemData, 1)
	}
	store := []byte{0, 1}
	store = binary.BigEndian.AppendUint32(store, 12)
	store = append(store, 0, 1)
	store = binary.BigEndian.AppendUint32(store, uint32(12+len(regionList)))
	store = append(store, regionList...)
	store = append(store, itemData...)
	// Every glyph maps to the only entry of the advance map.
	advanceMap := []byte{0, 0, 0, 1, 0}
	hvar := []byte{0, 1, 0, 0}
	hvar = binary.BigEndian.AppendUint32(hvar, 20)
	hvar = binary.BigEndian.AppendUint32(hvar, uint32(20+len(store)))
	hvar = append(hvar, make([]byte, 8)...)
	hvar = append(hvar, store...)
	hvar = append(hvar, advanceMap...)
	tables["HVAR"] = hvar
	maxp := append([]byte(nil), tables["maxp"]...)
	binary.BigEndian.PutUint16(maxp[4:], 0xFFFF)
	tables["maxp"] = maxp

	start := time.Now()
	ParseInstance(writeSFNT(version, tables), 0, []Coord{{"wght", 900}})
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("instancing took %v", d)
	}
}
