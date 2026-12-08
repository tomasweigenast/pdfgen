package fonts

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/go-text/typesetting/font/opentype"
)

// loadFace returns the loader of face index of the font data. The parser
// reads the table directory of every face of a collection, and the faces
// of a hostile collection can all share one directory of thousands of
// tables, so a collection is shown to the parser as if it held only the
// face asked for: its header is replaced by one with a single offset, and
// every other byte stays where it was. Other data is parsed whole.
func loadFace(data []byte, index int) (*opentype.Loader, error) {
	if !bytes.HasPrefix(data, []byte("ttcf")) || len(data) < 12 {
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
	o := &overlay{data: data}
	copy(o.head[:], data[:8])
	binary.BigEndian.PutUint32(o.head[8:], 1)
	copy(o.head[12:], data[12+4*index:16+4*index])
	loaders, err := opentype.NewLoaders(io.NewSectionReader(o, 0, int64(len(data))))
	if err != nil {
		return nil, err
	}
	return loaders[0], nil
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
