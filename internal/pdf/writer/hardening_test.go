package writer

import (
	"bufio"
	"bytes"
	"io"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// A reader turns an unescaped carriage return in a literal string into a line
// feed, and CRLF into a single one (ISO 32000-1 §7.3.4.2), so the writer
// escapes it to keep arbitrary bytes, such as a file identifier, intact.
func TestLiteralStringKeepsCarriageReturns(t *testing.T) {
	in := []byte("a\rb\r\nc\n\r")
	for name, s := range map[string]String{"literal": Literal(in), "text": Text(string(in))} {
		got, err := readAll(Append(nil, s))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got.(rStr), in) {
			t.Errorf("%s: reads back %q, want %q", name, got, in)
		}
	}
}

func TestIdentifierKeepsCarriageReturns(t *testing.T) {
	id := []byte("id\r\nwith\rbreaks")
	out := write(t, New(), WriteOptions{Identifier: id})
	i := strings.Index(out, "/ID ")
	got, err := readAll([]byte(out[i+4 : strings.Index(out, "\n>>\nstartxref")]))
	if err != nil {
		t.Fatal(err)
	}
	if first := got.(rArr)[0].(rStr); !bytes.Equal(first, id) {
		t.Errorf("/ID[0] reads back %q, want %q", first, id)
	}
}

// A classic cross-reference entry holds a ten digit offset, so a file whose
// objects start past 9999999999 cannot be indexed by the table.
func TestClassicXrefRejectsOffsetsOfMoreThanTenDigits(t *testing.T) {
	p := New()
	p.Add(&Stream{Data: []byte("x")})
	e := &encoder{w: bufio.NewWriter(io.Discard), objs: p.objects, pos: 9_999_999_999}
	e.writeClassic()
	if e.err == nil {
		t.Fatal("no error for an object at offset 10000000000 or more")
	}

	e = &encoder{w: bufio.NewWriter(io.Discard), objs: p.objects}
	e.writeClassic()
	if e.err != nil {
		t.Fatalf("small file: %v", e.err)
	}
}

// The version goes into the header line unescaped.
func TestWriteRejectsMalformedVersions(t *testing.T) {
	for _, v := range []string{"1.7\n%injected", "1.7 ", "x.y", "1", "1.", ".7", "1.7\r", "%PDF-1.7\n", "1.10"} {
		var buf bytes.Buffer
		if err := New().Write(&buf, WriteOptions{Version: v}); err == nil {
			t.Errorf("version %q: no error, wrote %q", v, buf.Bytes()[:min(buf.Len(), 40)])
		}
	}
	for _, v := range []string{"", "1.0", "1.7", "2.0", "1.5"} {
		if err := New().Write(io.Discard, WriteOptions{Version: v}); err != nil {
			t.Errorf("version %q: %v", v, err)
		}
	}
}

// A document can be written by several goroutines at once, each compressing
// its streams in parallel, and every file is the same.
func TestConcurrentWritesAreIdenticalAndLeaveNoGoroutines(t *testing.T) {
	p := manyStreams()
	o := WriteOptions{Compress: true}
	var want bytes.Buffer
	if err := p.Write(&want, o); err != nil {
		t.Fatal(err)
	}
	before := runtime.NumGoroutine()

	var wg sync.WaitGroup
	outputs := make([]bytes.Buffer, 8)
	for i := range outputs {
		wg.Go(func() {
			if err := p.Write(&outputs[i], o); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for i := range outputs {
		if !bytes.Equal(outputs[i].Bytes(), want.Bytes()) {
			t.Errorf("concurrent write %d differs", i)
		}
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("%d goroutines after writing, %d before", after, before)
	}
}
