package writer

import (
	"bytes"
	"strings"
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
