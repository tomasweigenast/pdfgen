package fonts

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/andybalholm/brotli"
	tdfont "github.com/tdewolff/font"
)

// The WOFF decoders inflate each compressed stream fully before comparing
// its size with the size the header declares, so a stream a few hundred
// kilobytes long that inflates to gigabytes is held in memory before it is
// rejected. checkInflation inflates the streams once beforehand into
// nothing, stopping as soon as one outgrows its declared size, which the
// decoders also cap at tdfont.MaxMemory. A valid file is decoded as before.

var errInflation = errors.New("compressed data is larger than declared")

func checkInflation(data []byte) error {
	switch string(data[:4]) {
	case "wOFF":
		return checkWOFF(data)
	case "wOF2":
		return checkWOFF2(data)
	}
	return nil
}

// inflatesWithin reports whether r yields at most n bytes.
func inflatesWithin(r io.Reader, n uint32) bool {
	got, err := io.Copy(io.Discard, io.LimitReader(r, int64(n)+1))
	return err == nil && got <= int64(n)
}

// checkWOFF checks the zlib stream of each table of a WOFF file (WOFF 1.0
// §5, §6). Malformed directories are left to the decoder.
func checkWOFF(data []byte) error {
	const header, entry = 44, 20
	if len(data) < header {
		return nil
	}
	n := int(binary.BigEndian.Uint16(data[12:]))
	for i := range n {
		e := data[min(header+i*entry, len(data)):]
		if len(e) < entry {
			return nil
		}
		offset := uint64(binary.BigEndian.Uint32(e[4:]))
		compLength := uint64(binary.BigEndian.Uint32(e[8:]))
		origLength := binary.BigEndian.Uint32(e[12:])
		if compLength == uint64(origLength) || offset+compLength > uint64(len(data)) {
			continue
		}
		if origLength > tdfont.MaxMemory {
			return fmt.Errorf("table %q: %w", e[:4], tdfont.ErrExceedsMemory)
		}
		zr, err := zlib.NewReader(bytes.NewReader(data[offset : offset+compLength]))
		if err != nil {
			continue
		}
		if !inflatesWithin(zr, origLength) {
			return fmt.Errorf("table %q: %w", e[:4], errInflation)
		}
	}
	return nil
}

// checkWOFF2 checks the brotli stream holding the tables of a WOFF2 file
// against the sum of their declared lengths (WOFF 2.0 §4.1, §5.2).
func checkWOFF2(data []byte) error {
	const header = 48
	if len(data) < header {
		return nil
	}
	n := int(binary.BigEndian.Uint16(data[12:]))
	compressed := binary.BigEndian.Uint32(data[20:])
	r := data[header:]
	var total uint64
	for range n {
		if len(r) < 1 {
			return nil
		}
		flags := r[0]
		r = r[1:]
		tag := flags & 0x3f
		if tag == 63 {
			if len(r) < 4 {
				return nil
			}
			r = r[4:]
		}
		orig, ok := readBase128(&r)
		if !ok {
			return nil
		}
		// The transformed glyf and loca tables, and hmtx with transform 1,
		// store a transformLength, which is what the stream holds for them
		// (WOFF 2.0 §5.1). The decoder rejects every other combination.
		version := flags >> 6
		const glyf, loca, hmtx = 10, 11, 3
		if (tag == glyf || tag == loca) && version == 0 || tag == hmtx && version == 1 {
			if orig, ok = readBase128(&r); !ok {
				return nil
			}
		}
		total += uint64(orig)
	}
	if total > uint64(tdfont.MaxMemory) {
		return fmt.Errorf("WOFF2 tables: %w", tdfont.ErrExceedsMemory)
	}
	if uint64(compressed) > uint64(len(r)) {
		return nil
	}
	if !inflatesWithin(brotli.NewReader(bytes.NewReader(r[:compressed])), uint32(total)) {
		return fmt.Errorf("WOFF2 tables: %w", errInflation)
	}
	return nil
}

// readBase128 reads a UIntBase128 (WOFF 2.0 §4.1).
func readBase128(r *[]byte) (uint32, bool) {
	var v uint32
	for i := 0; i < 5 && i < len(*r); i++ {
		b := (*r)[i]
		if i == 0 && b == 0x80 || v&0xfe000000 != 0 {
			return 0, false
		}
		v = v<<7 | uint32(b&0x7f)
		if b&0x80 == 0 {
			*r = (*r)[i+1:]
			return v, true
		}
	}
	return 0, false
}
