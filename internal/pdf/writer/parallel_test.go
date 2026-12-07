package writer

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"runtime"
	"testing"
)

// manyStreams returns a document with streams of several sizes, some of
// them with their own compression setting, between other objects.
func manyStreams() *PDF {
	r := rand.New(rand.NewPCG(5, 6))
	p := New()
	on, off := true, false
	for i := range 60 {
		data := make([]byte, r.IntN(1<<i%17+1))
		for j := range data {
			data[j] = byte('a' + r.IntN(4))
		}
		s := &Stream{Data: data}
		switch i % 5 {
		case 1:
			s.Compress = &off
		case 2:
			s.Compress = &on
		case 3:
			s.Dict = NewDict()
			s.Dict.Set("Index", Int(i))
		}
		p.Add(s)
		p.Add(Array{Int(i), Name(fmt.Sprint("n", i))})
	}
	return p
}

func TestStreamsCompressedInParallelAreWrittenInOrder(t *testing.T) {
	p := manyStreams()
	for _, o := range []WriteOptions{{Compress: true}, {Compress: true, Version: "1.4"}, {}, {Version: "1.4"}} {
		var want bytes.Buffer
		previous := runtime.GOMAXPROCS(1)
		err := p.Write(&want, o)
		runtime.GOMAXPROCS(previous)
		if err != nil {
			t.Fatal(err)
		}
		for range 5 {
			var got bytes.Buffer
			if err := p.Write(&got, o); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want.Bytes()) {
				t.Fatalf("%+v: the file differs from the one written by one thread", o)
			}
		}
	}
}

func TestStreamsCompressedInParallelHaveTheirData(t *testing.T) {
	p := New()
	a, b := []byte("first stream data"), []byte("second stream, other data")
	refs := []Ref{p.Add(&Stream{Data: a}), p.Add(&Stream{Data: b})}
	out := write(t, p, WriteOptions{Compress: true, Version: "1.4"})
	for i, data := range [][]byte{a, b} {
		obj := fmt.Sprintf("\n%d 0 obj\n", refs[i].Num)
		start := bytes.Index([]byte(out), []byte(obj))
		want := (&Stream{Data: data}).appendTo(nil, true)
		if start < 0 || !bytes.HasPrefix([]byte(out[start+len(obj):]), want) {
			t.Errorf("object %d does not hold its stream", refs[i].Num)
		}
	}
}
