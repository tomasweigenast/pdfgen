package fonts

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
)

// loadFace returns the loader of face index of the font data. The parser
// reads the table directory of every face of a collection, and the faces
// of a hostile collection can all share one directory of thousands of
// tables, so a collection is shown to the parser as if it held only the
// face asked for: its header is replaced by one with a single offset, and
// every other byte stays where it was. Other data is parsed whole. The
// table records of the face are cut to the data first (see boundTables).
func loadFace(data []byte, index int) (*opentype.Loader, error) {
	if !bytes.HasPrefix(data, []byte("ttcf")) || len(data) < 12 {
		if isSFNT(data) {
			data = boundTables(data, 0)
		}
		loaders, err := opentype.NewLoaders(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if index < 0 || index >= len(loaders) {
			return nil, fmt.Errorf("font index %d out of range (%d faces)", index, len(loaders))
		}
		return loaders[index], nil
	}
	n := int64(binary.BigEndian.Uint32(data[8:]))
	if index < 0 || int64(index) >= n || int64(len(data)) < 16+4*int64(index) {
		return nil, fmt.Errorf("font index %d out of range (%d faces)", index, n)
	}
	// The TTC header is the tag, the version, the number of fonts and their
	// offsets (OpenType, font collections).
	dir := int64(binary.BigEndian.Uint32(data[12+4*index:]))
	if dir >= int64(len(data)) || !isSFNT(data[dir:]) {
		return nil, fmt.Errorf("face %d of the collection is not an sfnt", index)
	}
	o := &overlay{data: boundTables(data, int(dir))}
	copy(o.head[:], data[:8])
	binary.BigEndian.PutUint32(o.head[8:], 1)
	copy(o.head[12:], data[12+4*index:16+4*index])
	loaders, err := opentype.NewLoaders(io.NewSectionReader(o, 0, int64(len(data))))
	if err != nil {
		return nil, err
	}
	return loaders[0], nil
}

// isSFNT reports whether data starts with an sfnt version tag (OpenType,
// table directory).
func isSFNT(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	switch string(data[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "true", "typ1":
		return true
	}
	return false
}

// boundTables returns the font data with the table records of the table
// directory at dir cut to the end of the data, copying the data when one
// needs it. The parser allocates the length a record declares before it
// reads the table, so a record declaring gigabytes in a small file would
// allocate them. Cutting the table matches what HarfBuzz reads of it.
func boundTables(data []byte, dir int) []byte {
	if len(data) < dir+12 {
		return data
	}
	n := int(binary.BigEndian.Uint16(data[dir+4:]))
	out := data
	for i := range n {
		rec := dir + 12 + 16*i
		if len(data) < rec+16 {
			break
		}
		offset := uint64(binary.BigEndian.Uint32(data[rec+8:]))
		length := uint64(binary.BigEndian.Uint32(data[rec+12:]))
		if offset+length <= uint64(len(data)) {
			continue
		}
		if &out[0] == &data[0] {
			out = bytes.Clone(data)
		}
		binary.BigEndian.PutUint32(out[rec+12:], uint32(uint64(len(data))-min(offset, uint64(len(data)))))
	}
	return out
}

// overlay reads data with its first bytes replaced by head.
type overlay struct {
	head [16]byte
	data []byte
}

func (o *overlay) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("negative offset %d", off)
	}
	if off >= int64(len(o.data)) {
		return 0, io.EOF
	}
	n := copy(p, o.data[off:])
	if off < int64(len(o.head)) {
		copy(p, o.head[off:])
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
