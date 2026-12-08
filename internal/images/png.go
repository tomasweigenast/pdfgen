package images

import (
	"bytes"
	"compress/zlib"
)

// predictorFilter filters every row of a bpp-bytes-per-pixel image the way PNG
// does (PNG 1.5 §9) and prepends the filter type to each row. The filter of
// a row is the one that minimizes the sum of absolute values of its bytes,
// read as signed. It is the format that /Predictor 15 expects
// (ISO 32000-1 §7.4.4.4).
func predictorFilter(samples []byte, width, height, bpp int) []byte {
	out := make([]byte, 0, height*(width*bpp+1))
	filterRows(samples, width, height, bpp, func(row []byte) { out = append(out, row...) })
	return out
}

// filterRows calls yield with each row of samples filtered as
// predictorFilter does, the filter type first. The row is reused between
// calls.
func filterRows(samples []byte, width, height, bpp int, yield func(row []byte)) {
	stride := width * bpp
	dst := make([]byte, stride+1)
	zero := make([]byte, stride)
	for y := range height {
		row := samples[y*stride : (y+1)*stride]
		prior := zero
		if y > 0 {
			prior = samples[(y-1)*stride : y*stride]
		}
		// The sums of the filtered rows, in filter order: the first
		// smallest one wins.
		sums := [5]int{
			filteredSum(row, nil, nil, bpp, 0),
			filteredSum(row, prior, nil, bpp, 1),
			filteredSum(row, prior, nil, bpp, 2),
			filteredSum(row, prior, nil, bpp, 3),
			filteredSum(row, prior, nil, bpp, 4),
		}
		best := 0
		for kind := 1; kind < len(sums); kind++ {
			if sums[kind] < sums[best] {
				best = kind
			}
		}
		dst[0] = byte(best)
		filteredSum(row, prior, dst[1:], bpp, best)
		yield(dst)
	}
}

// deflateFiltered compresses samples filtered as predictorFilter does, a
// row at a time, so that no filtered copy of the whole image is held.
func deflateFiltered(samples []byte, width, height, bpp int, best bool) []byte {
	level := zlib.DefaultCompression
	if best {
		level = zlib.BestCompression
	}
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, level)
	filterRows(samples, width, height, bpp, func(row []byte) { _, _ = zw.Write(row) })
	_ = zw.Close()
	return buf.Bytes()
}

// filteredSum returns the sum of the absolute values, read as signed, of
// row filtered with the filter of a kind, and writes the filtered row to dst
// when it is not nil.
func filteredSum(row, prior, dst []byte, bpp, kind int) int {
	sum := 0
	put := func(x int, v byte) {
		if dst != nil {
			dst[x] = v
		}
		sum += abs(int(int8(v)))
	}
	n := min(bpp, len(row))
	switch kind {
	case 0:
		for x, v := range row {
			put(x, v)
		}
	case 1:
		for x := range n {
			put(x, row[x])
		}
		for x := n; x < len(row); x++ {
			put(x, row[x]-row[x-bpp])
		}
	case 2:
		for x := range row {
			put(x, row[x]-prior[x])
		}
	case 3:
		for x := range n {
			put(x, row[x]-prior[x]/2)
		}
		for x := n; x < len(row); x++ {
			put(x, row[x]-byte((int(row[x-bpp])+int(prior[x]))/2))
		}
	case 4:
		for x := range n {
			put(x, row[x]-paeth(0, prior[x], 0))
		}
		for x := n; x < len(row); x++ {
			put(x, row[x]-paeth(row[x-bpp], prior[x], prior[x-bpp]))
		}
	}
	return sum
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
