package images

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// jpegInfo is what the PDF needs to know about a JPEG file, read from its
// marker segments without decoding the scan (ITU T.81 §B.1).
type jpegInfo struct {
	width, height int
	components    int
	precision     int
	// adobe reports an APP14 segment. Adobe writes CMYK data inverted, so the
	// PDF has to invert it back.
	adobe bool
	// rgb reports three components that the Go decoder reads as RGB rather
	// than YCbCr, which it decodes to RGBA.
	rgb bool
	// progressive reports a SOF2 frame, whose decoding keeps the
	// coefficients of every block until the last scan.
	progressive bool
	// sampling holds the horizontal (high nibble) and vertical (low nibble)
	// sampling factors of each component.
	sampling []byte
}

// coefficientBytes is the memory that the Go decoder takes for the
// coefficients of a progressive JPEG: 64 32-bit values per block of each
// component, over a whole number of MCUs. A single component is not
// subsampled whatever its factors say (ITU T.81 §A.2).
func (info jpegInfo) coefficientBytes() int64 {
	if !info.progressive {
		return 0
	}
	factors := func(hv byte) (int64, int64) {
		if info.components == 1 {
			return 1, 1
		}
		return max(1, int64(hv>>4)), max(1, int64(hv&15))
	}
	var maxH, maxV, blocks int64 = 1, 1, 0
	for _, hv := range info.sampling {
		h, v := factors(hv)
		maxH, maxV = max(maxH, h), max(maxV, v)
		blocks += h * v
	}
	mcusX := (int64(info.width) + 8*maxH - 1) / (8 * maxH)
	mcusY := (int64(info.height) + 8*maxV - 1) / (8 * maxV)
	return mcusX * mcusY * blocks * 64 * 4
}

func scanJPEG(data []byte) (jpegInfo, error) {
	var info jpegInfo
	// What image/jpeg looks at to tell RGB from YCbCr: a JFIF APP0, the
	// transform of an Adobe APP14 and the component identifiers.
	var jfif, adobeTransformValid bool
	var adobeTransform byte
	var ids []byte
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return info, errors.New("missing JPEG start of image")
	}
	// The segments are walked as image/jpeg walks them, so that the frame
	// read here is the one it decodes: bytes before a marker are skipped,
	// "ff 00" is padding, and only restart markers stand alone.
	pos := 2
walk:
	for {
		for pos < len(data) && data[pos] != 0xff {
			pos++
		}
		if pos+2 > len(data) {
			break
		}
		marker := data[pos+1]
		pos += 2
		if marker == 0x00 {
			continue
		}
		for marker == 0xff {
			if pos >= len(data) {
				break walk
			}
			marker = data[pos]
			pos++
		}
		if marker == 0xd9 {
			break
		}
		if marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if pos+2 > len(data) {
			break
		}
		size := int(binary.BigEndian.Uint16(data[pos:]))
		if size < 2 {
			return info, errors.New("short JPEG segment")
		}
		if pos+size > len(data) {
			break
		}
		segment := data[pos+2 : pos+size]
		switch {
		case isSOF(marker):
			if marker != 0xc0 && marker != 0xc1 && marker != 0xc2 {
				return info, fmt.Errorf("unsupported JPEG process %#x", marker)
			}
			if info.components != 0 {
				return info, errors.New("multiple JPEG frame headers")
			}
			if len(segment) < 6 {
				return info, errors.New("truncated JPEG frame header")
			}
			info.precision = int(segment[0])
			info.height = int(binary.BigEndian.Uint16(segment[1:]))
			info.width = int(binary.BigEndian.Uint16(segment[3:]))
			info.components = int(segment[5])
			info.progressive = marker == 0xc2
			for i := 6; i+1 < len(segment) && len(info.sampling) < info.components; i += 3 {
				ids = append(ids, segment[i])
				info.sampling = append(info.sampling, segment[i+1])
			}
		case marker == 0xe0:
			if len(segment) >= 5 {
				jfif = string(segment[:5]) == "JFIF\x00"
			}
		case marker == 0xee:
			info.adobe = true
			if len(segment) >= 12 && string(segment[:5]) == "Adobe" {
				adobeTransformValid, adobeTransform = true, segment[11]
			}
		case marker == 0xda:
			break walk
		}
		pos += size
	}
	if info.components == 0 {
		return info, errors.New("missing JPEG frame header")
	}
	if info.components == 3 && !jfif {
		info.rgb = adobeTransformValid && adobeTransform == 0 ||
			len(ids) == 3 && ids[0] == 'R' && ids[1] == 'G' && ids[2] == 'B'
	}
	if info.precision != 8 {
		return info, fmt.Errorf("unsupported JPEG precision %d", info.precision)
	}
	if info.width == 0 || info.height == 0 {
		return info, errors.New("JPEG without dimensions")
	}
	return info, nil
}

// isSOF reports whether marker starts a frame header: SOF0 to SOF15 except
// DHT, JPG and DAC.
func isSOF(marker byte) bool {
	return marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc
}
