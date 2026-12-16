package writer

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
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

func TestCompressionLevels(t *testing.T) {
	p := manyStreams()
	write := func(level int) ([]byte, error) {
		var b bytes.Buffer
		err := p.Write(&b, WriteOptions{Compress: true, CompressionLevel: level})
		return b.Bytes(), err
	}
	sizes := map[int]int{}
	for _, level := range []int{1, 6, 9} {
		first, err := write(level)
		if err != nil {
			t.Fatal(err)
		}
		for _, procs := range []int{1, 2, 8} {
			old := runtime.GOMAXPROCS(procs)
			again, err := write(level)
			runtime.GOMAXPROCS(old)
			if err != nil || !bytes.Equal(first, again) {
				t.Fatalf("level %d, %d threads: different bytes or error %v", level, procs, err)
			}
		}
		sizes[level] = len(first)
	}
	if !(sizes[1] > sizes[9]) {
		t.Errorf("sizes by level %v: level 1 should make a larger file than level 9", sizes)
	}
	def, err := write(0)
	if err != nil {
		t.Fatal(err)
	}
	nine, _ := write(9)
	if !bytes.Equal(def, nine) {
		t.Error("level 0 is not level 9")
	}
	for _, level := range []int{-1, 10} {
		if _, err := write(level); err == nil {
			t.Errorf("level %d was accepted", level)
		}
	}
}

func TestEveryLevelGivesDecodableStreams(t *testing.T) {
	p := manyStreams()
	for level := 1; level <= 9; level++ {
		var b bytes.Buffer
		if err := p.Write(&b, WriteOptions{Compress: true, CompressionLevel: level}); err != nil {
			t.Fatal(err)
		}
		n := 0
		rest := b.Bytes()
		for {
			i := bytes.Index(rest, []byte("/FlateDecode"))
			if i < 0 {
				break
			}
			rest = rest[i:]
			start := bytes.Index(rest, []byte("\nstream\n"))
			end := bytes.Index(rest, []byte("\nendstream"))
			if start < 0 || end < start {
				t.Fatalf("level %d: stream not found", level)
			}
			zr, err := zlib.NewReader(bytes.NewReader(rest[start+len("\nstream\n") : end]))
			if err != nil {
				t.Fatalf("level %d: %v", level, err)
			}
			if _, err := io.Copy(io.Discard, zr); err != nil {
				t.Fatalf("level %d: %v", level, err)
			}
			rest = rest[end:]
			n++
		}
		if n == 0 {
			t.Fatalf("level %d: no compressed streams", level)
		}
	}
}
