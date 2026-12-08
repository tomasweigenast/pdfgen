package writer

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"testing"
	"unicode/utf16"
)

// objectTree builds an object that holds every kind of value the writer
// serializes, taking names, strings and numbers from untrusted input, and the
// value a conforming reader must read back from it.
func objectTree(key, name string, lit []byte, text string, f float64, n int64) (Object, rDict) {
	nested := NewDict(Name(name), Name(key))
	obj := NewDict(
		Name(key), Array{
			Name(name), Literal(lit), Hex(lit), Text(text), Real(f), Int(n),
			Ref{Num: 3}, Bool(true), Null{}, nested, Array{}, Name(""),
		},
		"After", Int(1),
	)

	var textBytes []byte
	if t := Text(text); t.hex {
		u := make([]uint16, 0, len(t.b)/2)
		for i := 2; i+1 < len(t.b); i += 2 {
			u = append(u, uint16(t.b[i])<<8|uint16(t.b[i+1]))
		}
		textBytes = []byte(string(utf16.Decode(u)))
		text = string([]rune(text)) // invalid UTF-8 reads back as U+FFFD
		if string(textBytes) != text {
			panic("Text did not encode as UTF-16")
		}
	}

	// A reader holds neither NaN nor infinity: they are written as the
	// closest real.
	switch {
	case math.IsNaN(f):
		f = 0
	case math.IsInf(f, 0):
		f = math.Copysign(math.MaxFloat32, f)
	}
	var real any = f
	want := rDict{
		keys: []rName{rName(key), "After"},
		vals: []any{
			rArr{
				rName(name), rStr(lit), rStr(lit), nil, real, n,
				rRef(3), true, nil,
				rDict{keys: []rName{rName(name)}, vals: []any{rName(key)}},
				rArr{}, rName(""),
			},
			int64(1),
		},
	}
	// Text reads back as its bytes: ASCII as is, others as UTF-16BE.
	want.vals[0].(rArr)[3] = rStr(Text(text).Bytes())
	return obj, want
}

// sameValue compares a value read back with the one expected, with reals
// compared at the six decimals the writer keeps.
func sameValue(got, want any) bool {
	switch w := want.(type) {
	case float64:
		var g float64
		switch v := got.(type) {
		case float64:
			g = v
		case int64:
			g = float64(v)
		default:
			return false
		}
		return math.Abs(g-w) <= 5e-7
	case int64:
		g, ok := got.(int64)
		return ok && g == w
	case rStr:
		g, ok := got.(rStr)
		return ok && bytes.Equal(g, w)
	case rArr:
		g, ok := got.(rArr)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range w {
			if !sameValue(g[i], w[i]) {
				return false
			}
		}
		return true
	case rDict:
		g, ok := got.(rDict)
		if !ok || !reflect.DeepEqual(g.keys, w.keys) || len(g.vals) != len(w.vals) {
			return false
		}
		for i := range w.vals {
			if !sameValue(g.vals[i], w.vals[i]) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(got, want)
}

// readAll reads b as exactly one object.
func readAll(b []byte) (any, error) {
	r := &reader{b: b}
	o, err := r.object()
	if err != nil {
		return nil, err
	}
	if !r.done() {
		return nil, fmt.Errorf("trailing input after the object: %q", r.b[r.pos:])
	}
	return o, nil
}

func checkObject(t *testing.T, key, name string, lit []byte, text string, f float64, n int64) {
	t.Helper()
	obj, want := objectTree(key, name, lit, text, f, n)
	data := Append(nil, obj)
	got, err := readAll(data)
	if err != nil {
		t.Fatalf("cannot read back %q: %v", data, err)
	}
	if !sameValue(got, want) {
		t.Fatalf("read back %#v\nwant %#v\nfrom %q", got, want, data)
	}
}

// FuzzWriteObjects serializes names, strings and numbers taken from the input,
// reads them back with an independent reader and compares: a value must never
// close its object or open another, whatever bytes it holds.
func FuzzWriteObjects(f *testing.F) {
	f.Add("Key", "Name", []byte("text"), "text", 1.5, int64(7))
	f.Add("", "", []byte(nil), "", 0.0, int64(0))
	f.Add("A B", "#", []byte("a)b(c\\"), "x", -0.0000001, int64(-1))
	f.Add("/>>/", "%<<(", []byte(")>> /Evil (x"), ")>>", 1e300, int64(math.MaxInt64))
	f.Add("\x00\xff\x7f\n", "\t\r\n", []byte("\r\n\r\x00\xff"), "line\r\nbreak\r", math.Inf(1), int64(math.MinInt64))
	f.Add("é", "日本語", []byte{0xfe, 0xff, 0x00, 0x41}, "héllo \U0001F600", math.NaN(), int64(1<<40))
	f.Add("k", "endobj\nstream", []byte("endstream\nendobj\n"), "\xff\xfe", 123456789.1234567, int64(0))
	f.Fuzz(func(t *testing.T, key, name string, lit []byte, text string, fl float64, n int64) {
		checkObject(t, key, name, lit, text, fl, n)
	})
}

// FuzzWriteDocument writes a whole file around the objects of the input, in
// each serialization, and checks the structure a reader relies on: the offsets
// of the cross-reference table or stream, the length of every stream and the
// contents of the object stream.
func FuzzWriteDocument(f *testing.F) {
	f.Add("Key", "Name", []byte("stream data"), "text", 1.5, uint8(0))
	f.Add("A", "endstream", []byte("\nendstream\nendobj\n"), "\r", -2.25, uint8(1))
	f.Add("", "", []byte(nil), "", 0.0, uint8(2))
	f.Add("/>>", "\x00", bytes.Repeat([]byte("0 0 m 1 1 l S\n"), 100), "日本語", 1e18, uint8(3))
	f.Fuzz(func(t *testing.T, key, name string, data []byte, text string, fl float64, mode uint8) {
		if len(data) > 1<<16 {
			return
		}
		p := New()
		obj, want := objectTree(key, name, data, text, fl, int64(mode))
		p.Add(obj)
		compressStream := mode&1 != 0
		p.Add(&Stream{Dict: NewDict(Name(key), Name(name)), Data: data, Compress: &compressStream})
		p.Add(Text(text))
		p.Info().Set("Title", Text(text))

		opts := WriteOptions{
			Version:  []string{"1.4", "1.7", "2.0"}[int(mode>>1)%3],
			Compress: mode&8 != 0,
		}
		if mode&16 != 0 {
			opts.Identifier = data
		}
		opts.OmitID = mode&32 != 0

		var buf bytes.Buffer
		if err := p.Write(&buf, opts); err != nil {
			t.Fatal(err)
		}
		var again bytes.Buffer
		if err := p.Write(&again, opts); err != nil || !bytes.Equal(buf.Bytes(), again.Bytes()) {
			t.Fatalf("writing twice differs (err %v)", err)
		}
		checkFile(t, buf.Bytes(), opts, want, data)
	})
}

// objectAt reads the indirect object whose "N 0 obj" starts at off, returning
// its value and, for a stream, its data.
func objectAt(t *testing.T, file []byte, off int64, num int) (any, []byte) {
	t.Helper()
	if off < 0 || off >= int64(len(file)) {
		t.Fatalf("object %d: offset %d outside the file", num, off)
	}
	r := &reader{b: file, pos: int(off)}
	head := fmt.Sprintf("%d 0 obj\n", num)
	if !bytes.HasPrefix(file[off:], []byte(head)) {
		t.Fatalf("offset %d of object %d holds %q", off, num, file[off:min(int(off)+20, len(file))])
	}
	r.pos += len(head)
	v, err := r.object()
	if err != nil {
		t.Fatalf("object %d: %v", num, err)
	}
	rest := file[r.pos:]
	if bytes.HasPrefix(rest, []byte("\nstream\n")) {
		d, ok := v.(rDict)
		if !ok {
			t.Fatalf("object %d: stream without a dictionary", num)
		}
		length := int64(-1)
		for i, k := range d.keys {
			if k == "Length" {
				length, _ = d.vals[i].(int64)
			}
		}
		start := r.pos + len("\nstream\n")
		if length < 0 || start+int(length) > len(file) {
			t.Fatalf("object %d: bad /Length %d", num, length)
		}
		body := file[start : start+int(length)]
		if tail := file[start+int(length):]; !bytes.HasPrefix(tail, []byte("\nendstream\nendobj\n")) {
			t.Fatalf("object %d: /Length %d does not end the stream: %q", num, length, tail[:min(len(tail), 24)])
		}
		return v, body
	}
	if !bytes.HasPrefix(rest, []byte("\nendobj\n")) {
		t.Fatalf("object %d does not end with endobj: %q", num, rest[:min(len(rest), 24)])
	}
	return v, nil
}

func inflate(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("zlib: %v", err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("zlib: %v", err)
	}
	return out
}

func lookup(d rDict, key rName) (any, bool) {
	for i, k := range d.keys {
		if k == key {
			return d.vals[i], true
		}
	}
	return nil, false
}

// streamPayload returns the decoded data of a stream.
func streamPayload(t *testing.T, d rDict, body []byte) []byte {
	t.Helper()
	if f, ok := lookup(d, "Filter"); ok {
		if f != rName("FlateDecode") {
			t.Fatalf("unexpected filter %v", f)
		}
		return inflate(t, body)
	}
	return body
}

func checkFile(t *testing.T, file []byte, opts WriteOptions, want rDict, data []byte) {
	t.Helper()
	if !bytes.HasPrefix(file, []byte("%PDF-"+opts.Version+"\n")) {
		t.Fatalf("bad header %q", file[:min(len(file), 16)])
	}
	if !bytes.HasSuffix(file, []byte("\nstartxref\n"+strconv.Itoa(startXref(t, file))+"\n%%EOF\n")) {
		t.Fatalf("bad end of file")
	}
	pos := int64(startXref(t, file))

	offsets := map[int]int64{}
	packed := map[int]int{} // object number -> index in the object stream
	var objStm int
	if opts.Version >= "1.5" && opts.Compress {
		xv, body := objectAt(t, file, pos, indirectNumber(t, file, pos))
		xd := xv.(rDict)
		w, _ := lookup(xd, "W")
		widths := w.(rArr)
		w1, w2, w3 := int(widths[0].(int64)), int(widths[1].(int64)), int(widths[2].(int64))
		rows := streamPayload(t, xd, body)
		size, _ := lookup(xd, "Size")
		if len(rows) != (w1+w2+w3)*int(size.(int64)) {
			t.Fatalf("xref stream has %d bytes for %d entries", len(rows), size)
		}
		field := func(b []byte) int64 {
			var v int64
			for _, c := range b {
				v = v<<8 | int64(c)
			}
			return v
		}
		for num := 1; num < int(size.(int64)); num++ {
			row := rows[num*(w1+w2+w3):]
			f2, f3 := field(row[w1:w1+w2]), field(row[w1+w2:w1+w2+w3])
			switch field(row[:w1]) {
			case 1:
				offsets[num] = f2
			case 2:
				objStm = int(f2)
				packed[num] = int(f3)
			default:
				t.Fatalf("object %d has type %d", num, field(row[:w1]))
			}
		}
	} else {
		if !bytes.HasPrefix(file[pos:], []byte("xref\n0 ")) {
			t.Fatalf("startxref %d does not point at xref: %q", pos, file[pos:min(int(pos)+12, len(file))])
		}
		r := &reader{b: file, pos: int(pos) + len("xref\n0 ")}
		count, _ := strconv.Atoi(string(r.regular()))
		r.skipSpace()
		if !bytes.HasPrefix(file[r.pos:], []byte("0000000000 65535 f \n")) {
			t.Fatalf("xref free entry: %q", file[r.pos:r.pos+20])
		}
		r.pos += 20
		for num := 1; num < count; num++ {
			entry := file[r.pos : r.pos+20]
			if entry[10] != ' ' || entry[16] != ' ' || entry[17] != 'n' || entry[18] != ' ' || entry[19] != '\n' {
				t.Fatalf("xref entry %d is not 20 bytes of the form 'oooooooooo ggggg n \\n': %q", num, entry)
			}
			off, err := strconv.ParseInt(string(entry[:10]), 10, 64)
			if err != nil {
				t.Fatalf("xref entry %d: %v", num, err)
			}
			offsets[num] = off
			r.pos += 20
		}
		if !bytes.HasPrefix(file[r.pos:], []byte("trailer\n")) {
			t.Fatalf("no trailer after the xref table: %q", file[r.pos:min(r.pos+12, len(file))])
		}
		r.pos += len("trailer\n")
		tr, err := r.object()
		if err != nil {
			t.Fatalf("trailer: %v", err)
		}
		checkTrailer(t, tr.(rDict), opts, count)
	}

	values := map[int]any{}
	var streams = map[int][]byte{}
	for num, off := range offsets {
		v, body := objectAt(t, file, off, num)
		values[num] = v
		if body != nil {
			d, _ := v.(rDict)
			streams[num] = streamPayload(t, d, body)
		}
	}
	if objStm != 0 {
		d := values[objStm].(rDict)
		stm := streams[objStm]
		n, _ := lookup(d, "N")
		first, _ := lookup(d, "First")
		ir := &reader{b: stm[:first.(int64)]}
		type entry struct{ num, off int }
		var index []entry
		for range int(n.(int64)) {
			a, _ := strconv.Atoi(string(ir.regularAfterSpaceMust()))
			b, _ := strconv.Atoi(string(ir.regularAfterSpaceMust()))
			index = append(index, entry{a, b})
		}
		for i, e := range index {
			if packed[e.num] != i {
				t.Fatalf("object %d is slot %d of the object stream, the xref says %d", e.num, i, packed[e.num])
			}
			r := &reader{b: stm, pos: int(first.(int64)) + e.off}
			v, err := r.object()
			if err != nil {
				t.Fatalf("packed object %d: %v", e.num, err)
			}
			end := int(first.(int64)) + e.off + 0
			_ = end
			values[e.num] = v
		}
	}

	if want.keys != nil {
		if v, ok := values[3]; !ok || !sameValue(v, want) {
			t.Fatalf("object 3 reads back as %#v, want %#v", v, want)
		}
	}
	// Object 4 is the stream added by the test.
	if body, ok := streams[4]; !ok || !bytes.Equal(body, data) {
		t.Fatalf("stream data differs: got %d bytes, want %d", len(body), len(data))
	}
	for _, num := range []int{1, 2} {
		if _, ok := values[num]; !ok {
			t.Fatalf("object %d is missing", num)
		}
	}
}

func (r *reader) regularAfterSpaceMust() []byte {
	b, _ := r.regularAfterSpace()
	return b
}

func startXref(t *testing.T, file []byte) int {
	t.Helper()
	i := bytes.LastIndex(file, []byte("\nstartxref\n"))
	if i < 0 {
		t.Fatal("no startxref")
	}
	r := &reader{b: file, pos: i + len("\nstartxref\n")}
	n, err := strconv.Atoi(string(r.regular()))
	if err != nil {
		t.Fatalf("startxref: %v", err)
	}
	return n
}

func indirectNumber(t *testing.T, file []byte, off int64) int {
	t.Helper()
	r := &reader{b: file, pos: int(off)}
	n, err := strconv.Atoi(string(r.regular()))
	if err != nil {
		t.Fatalf("object number at %d: %v", off, err)
	}
	return n
}

func checkTrailer(t *testing.T, d rDict, opts WriteOptions, size int) {
	t.Helper()
	if v, _ := lookup(d, "Size"); v != int64(size) {
		t.Fatalf("trailer /Size = %v, want %d", v, size)
	}
	if v, _ := lookup(d, "Root"); v != rRef(2) {
		t.Fatalf("trailer /Root = %v", v)
	}
	id, ok := lookup(d, "ID")
	if ok == opts.OmitID {
		t.Fatalf("trailer /ID present = %v with OmitID %v", ok, opts.OmitID)
	}
	if ok {
		a, _ := id.(rArr)
		if len(a) != 2 {
			t.Fatalf("/ID = %#v", id)
		}
		if len(opts.Identifier) > 0 && !bytes.Equal(a[0].(rStr), opts.Identifier) {
			t.Fatalf("/ID[0] = %q, want %q", a[0], opts.Identifier)
		}
		if len(a[1].(rStr)) != 32 {
			t.Fatalf("/ID[1] = %q", a[1])
		}
	}
}
