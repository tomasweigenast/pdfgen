package writer

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
)

// WriteOptions control the serialization of a document.
type WriteOptions struct {
	// Version is the header version, such as "1.7". Empty means "1.7".
	Version string
	// Identifier is the first element of the trailer /ID. Empty uses the
	// digest of the document, which is always the second element.
	Identifier []byte
	// OmitID leaves the /ID entry out.
	OmitID bool
	// Compress is the default for streams whose Compress field is nil. With
	// versions 1.5 and later it also packs every non-stream object into an
	// object stream and replaces the cross-reference table with a
	// cross-reference stream.
	Compress bool
	// CompressionLevel is the zlib level of the compressed streams, from 1
	// (fastest, largest output) to 9 (slowest, smallest). Zero means 9. The
	// same level always gives the same bytes.
	CompressionLevel int
}

const defaultVersion = "1.7"

// Write serializes the document. Every added object is written, in number
// order, whether or not it is reachable from the catalog. The document is
// not modified, so writing twice gives identical bytes.
func (p *PDF) Write(w io.Writer, o WriteOptions) error {
	if o.Version == "" {
		o.Version = defaultVersion
	}
	if !validVersion(o.Version) {
		return fmt.Errorf("writer: invalid PDF version %q", o.Version)
	}
	if o.CompressionLevel < 0 || o.CompressionLevel > zlib.BestCompression {
		return fmt.Errorf("writer: invalid compression level %d: want 0 to 9", o.CompressionLevel)
	}
	if o.CompressionLevel == 0 {
		o.CompressionLevel = DefaultCompressionLevel
	}
	objs := append([]Object(nil), p.objects...)
	for i, obj := range objs[1:] {
		if obj == nil {
			return fmt.Errorf("writer: object %d was reserved but never set", i+1)
		}
	}
	info := 0
	if p.info.Len() > 0 {
		objs = append(objs, p.info)
		info = len(objs) - 1
	}

	e := &encoder{w: bufio.NewWriter(w), opts: o, objs: objs, info: info}
	packed := o.Version >= "1.5" && o.Compress
	if packed {
		e.packObjects()
	}
	e.compressStreams()
	if packed {
		e.writeCompressed()
	} else {
		e.writeClassic()
	}
	if e.err != nil {
		return fmt.Errorf("writer: %w", e.err)
	}
	if err := e.w.Flush(); err != nil {
		return fmt.Errorf("writer: %w", err)
	}
	return nil
}

// validVersion reports whether v is a header version, a digit, a dot and a
// digit. The text goes into the header line as it is, so nothing else can be
// allowed, and the digits keep the version comparison of Write meaningful.
func validVersion(v string) bool {
	return len(v) == 3 && v[0] >= '0' && v[0] <= '9' && v[1] == '.' && v[2] >= '0' && v[2] <= '9'
}

// maxClassicOffset is the largest offset a cross-reference table entry holds:
// ten digits (ISO 32000-1 §7.5.4).
const maxClassicOffset = 9_999_999_999

type encoder struct {
	w    *bufio.Writer
	opts WriteOptions
	objs []Object // objs[0] is unused
	info int      // number of the information dictionary, 0 if absent
	pos  int64
	err  error
	// compressed holds the serialization of the streams to compress, by
	// object number.
	compressed [][]byte

	// The following are set when the objects are packed into an object
	// stream. plain holds the serialization of the objects that go into it,
	// by object number, packed their numbers, and index the table at the
	// start of the stream. objStm is the object stream and objStmData its
	// serialization when it was compressed with the streams.
	plain      [][]byte
	packed     []int
	index      []byte
	objStm     *Stream
	objStmData []byte
}

func (e *encoder) write(b []byte) {
	if e.err != nil {
		return
	}
	n, err := e.w.Write(b)
	e.pos += int64(n)
	e.err = err
}

// fail records err unless an earlier error is already recorded.
func (e *encoder) fail(err error) {
	if e.err == nil {
		e.err = err
	}
}

func (e *encoder) line(s string) { e.write([]byte(s + "\n")) }

func (e *encoder) writeHeader() {
	e.line("%PDF-" + e.opts.Version)
	e.write([]byte("%\xf0\x9f\x96\xa4\n"))
}

// writeIndirect writes "N 0 obj", the serialized data and "endobj".
func (e *encoder) writeIndirect(num int, data []byte) {
	e.write(strconv.AppendInt(nil, int64(num), 10))
	e.write([]byte(" 0 obj\n"))
	e.write(data)
	e.write([]byte("\nendobj\n"))
}

func (e *encoder) data(num int) []byte {
	if e.compressed != nil && e.compressed[num] != nil {
		data := e.compressed[num]
		e.compressed[num] = nil
		return data
	}
	return e.serialize(num)
}

// serialize returns the serialization of object num, streams compressed at
// the level of the options.
func (e *encoder) serialize(num int) []byte {
	if s, ok := e.objs[num].(*Stream); ok {
		return s.encode(nil, e.opts.Compress, e.opts.CompressionLevel)
	}
	return e.objs[num].appendTo(nil, e.opts.Compress)
}

// packObjects serializes the objects that are not streams and builds the
// object stream that holds them, to be compressed along with the other
// streams.
func (e *encoder) packObjects() {
	n := len(e.objs)
	e.plain = make([][]byte, n)
	for num := 1; num < n; num++ {
		if _, isStream := e.objs[num].(*Stream); isStream {
			continue
		}
		e.plain[num] = e.objs[num].appendTo(nil, true)
		e.packed = append(e.packed, num)
	}
	parts := [][]byte{nil}
	off := 0
	for i, num := range e.packed {
		if i > 0 {
			e.index = append(e.index, ' ')
		}
		e.index = strconv.AppendInt(e.index, int64(num), 10)
		e.index = append(e.index, ' ')
		e.index = strconv.AppendInt(e.index, int64(off), 10)
		off += len(e.plain[num]) + 1
		parts = append(parts, e.plain[num])
	}
	parts[0] = e.index
	compress := true
	e.objStm = &Stream{
		Dict:     NewDict("Type", Name("ObjStm"), "N", len(e.packed), "First", len(e.index)+1),
		Data:     bytes.Join(parts, []byte("\n")),
		Compress: &compress,
	}
}

// compressStreams serializes the streams to compress, and the object stream
// if there is one, in parallel, as the compression takes most of the time of
// writing. They are then written in order, so the file does not depend on
// the number of threads. A few goroutines get most of the gain; each one
// more keeps a compressor of about a megabyte.
func (e *encoder) compressStreams() {
	var nums []int
	for num, obj := range e.objs {
		if s, ok := obj.(*Stream); ok && len(s.Data) > 0 && s.compressed(e.opts.Compress) {
			nums = append(nums, num)
		}
	}
	jobs := len(nums)
	if e.objStm != nil {
		jobs++
	}
	workers := min(runtime.GOMAXPROCS(0), 4, jobs)
	if workers < 2 {
		return
	}
	e.compressed = make([][]byte, len(e.objs))
	// The object stream holds every small object, so it is the largest job
	// of many documents: it goes first.
	first := 0
	if e.objStm != nil {
		first = 1
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= jobs {
					return
				}
				if i < first {
					e.objStmData = e.objStm.encode(nil, true, e.opts.CompressionLevel)
					continue
				}
				num := nums[i-first]
				e.compressed[num] = e.serialize(num)
			}
		})
	}
	wg.Wait()
}

func (e *encoder) wantID() bool { return !e.opts.OmitID }

// idEntry returns the /ID array for the given digest of all object data.
func (e *encoder) idEntry(sum [md5.Size]byte) []byte {
	digest := []byte(hex.EncodeToString(sum[:]))
	first := e.opts.Identifier
	if len(first) == 0 {
		first = digest
	}
	var b []byte
	b = append(b, '[')
	b = Literal(first).appendTo(b, false)
	b = append(b, ' ')
	b = Literal(digest).appendTo(b, false)
	return append(b, ']')
}

func (e *encoder) writeClassic() {
	e.writeHeader()
	n := len(e.objs)
	offsets := make([]int64, n)
	h := md5.New()
	for num := 1; num < n; num++ {
		data := e.data(num)
		offsets[num] = e.pos
		e.writeIndirect(num, data)
		if e.wantID() {
			h.Write(data)
		}
	}
	// Offsets grow with the object number, so the last one is the largest.
	if last := offsets[n-1]; last > maxClassicOffset {
		e.fail(fmt.Errorf("object at offset %d is past what a cross-reference table holds", last))
		return
	}

	xref := e.pos
	e.line("xref")
	e.line("0 " + strconv.Itoa(n))
	e.line("0000000000 65535 f ")
	for num := 1; num < n; num++ {
		e.line(fmt.Sprintf("%010d 00000 n ", offsets[num]))
	}
	e.line("trailer")
	e.line("<<")
	e.line("/Size " + strconv.Itoa(n))
	e.line("/Root " + string(Ref{Num: 2}.appendTo(nil, false)))
	if e.info != 0 {
		e.line("/Info " + string(Ref{Num: e.info}.appendTo(nil, false)))
	}
	if e.wantID() {
		var sum [md5.Size]byte
		copy(sum[:], h.Sum(nil))
		e.line("/ID " + string(e.idEntry(sum)))
	}
	e.line(">>")
	e.line("startxref")
	e.line(strconv.FormatInt(xref, 10))
	e.line("%%EOF")
}

// writeCompressed writes every non-stream object into one object stream and
// indexes the file with a cross-reference stream (ISO 32000-1 §7.5.7,
// §7.5.8).
func (e *encoder) writeCompressed() {
	e.writeHeader()
	n := len(e.objs)
	compress := true

	datas := make([][]byte, n+1) // retained for the /ID digest
	offsets := make([]int64, n+2)
	slot := make(map[int]int, len(e.packed))
	for i, num := range e.packed {
		slot[num] = i
	}
	for num := 1; num < n; num++ {
		if _, packed := slot[num]; packed {
			datas[num] = e.plain[num]
			continue
		}
		datas[num] = e.data(num)
		offsets[num] = e.pos
		e.writeIndirect(num, datas[num])
	}

	objStmNum := n
	datas[objStmNum] = e.objStmData
	if datas[objStmNum] == nil {
		datas[objStmNum] = e.objStm.encode(nil, true, e.opts.CompressionLevel)
	}
	offsets[objStmNum] = e.pos
	e.writeIndirect(objStmNum, datas[objStmNum])

	xrefNum := n + 1
	xrefPos := e.pos
	offsets[xrefNum] = xrefPos
	// Field widths: the largest offset is the xref stream's own, and the
	// third field holds generation 65535 of the free head or an index.
	w2 := byteWidth(xrefPos)
	w3 := byteWidth(int64(max(65535, len(e.packed))))
	var rows []byte
	row := func(typ byte, f2, f3 int64) {
		rows = append(rows, typ)
		rows = appendBigEndian(rows, f2, w2)
		rows = appendBigEndian(rows, f3, w3)
	}
	row(0, 0, 65535)
	for num := 1; num <= xrefNum; num++ {
		if i, ok := slot[num]; ok {
			row(2, int64(objStmNum), int64(i))
			continue
		}
		row(1, offsets[num], 0)
	}

	d := NewDict(
		"Type", Name("XRef"),
		"Index", Array{Int(0), Int(xrefNum + 1)},
		"W", Array{Int(1), Int(w2), Int(w3)},
		"Size", xrefNum+1,
		"Root", Ref{Num: 2},
	)
	if e.info != 0 {
		d.Set("Info", Ref{Num: e.info})
	}
	if e.wantID() {
		h := md5.New()
		for num := 1; num <= objStmNum; num++ {
			h.Write(datas[num])
		}
		var sum [md5.Size]byte
		copy(sum[:], h.Sum(nil))
		d.Set("ID", rawObject(e.idEntry(sum)))
	}
	xref := &Stream{Dict: d, Data: rows, Compress: &compress}
	e.writeIndirect(xrefNum, xref.encode(nil, compress, e.opts.CompressionLevel))

	e.line("startxref")
	e.line(strconv.FormatInt(xrefPos, 10))
	e.line("%%EOF")
}

// rawObject is pre-serialized PDF syntax.
type rawObject []byte

func (r rawObject) appendTo(dst []byte, _ bool) []byte { return append(dst, r...) }

// byteWidth returns the number of bytes needed to hold v, at least one.
func byteWidth(v int64) int {
	w := 1
	for ; v > 0xff; v >>= 8 {
		w++
	}
	return w
}

func appendBigEndian(dst []byte, v int64, width int) []byte {
	for i := width - 1; i >= 0; i-- {
		dst = append(dst, byte(v>>(8*i)))
	}
	return dst
}
