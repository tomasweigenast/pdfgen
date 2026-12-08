package pdfwriter_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/pdfwriter"
)

func TestNewDictAcceptsNamesAndStrings(t *testing.T) {
	d := pdfwriter.NewDict(pdfwriter.Name("A"), 1, "B", 2.5, "C", true, "D", nil, "E", pdfwriter.Text("é"))
	want := []pdfwriter.Name{"A", "B", "C", "D", "E"}
	got := d.Keys()
	if len(got) != len(want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("key %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// NewDict documents that it panics on malformed arguments, which are a bug of
// the caller.
func TestNewDictPanicsOnMalformedArguments(t *testing.T) {
	for name, kv := range map[string][]any{
		"odd count":    {"A"},
		"bad key":      {3, 1},
		"bad value":    {"A", struct{}{}},
		"string value": {"A", "text"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			pdfwriter.NewDict(kv...)
		}()
	}
}

func TestTextChoosesItsEncoding(t *testing.T) {
	if got := string(pdfwriter.Text("plain").Bytes()); got != "plain" {
		t.Errorf("ASCII text = %q", got)
	}
	if got := pdfwriter.Text("é").Bytes(); len(got) != 4 || got[0] != 0xfe || got[1] != 0xff {
		t.Errorf("non-ASCII text = % x, want a UTF-16BE string with a byte order mark", got)
	}
}
