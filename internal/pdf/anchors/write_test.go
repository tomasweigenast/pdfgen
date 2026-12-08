package anchors_test

import (
	"bytes"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// nameTreeKeys returns the keys of the destinations name tree of catalog, as
// written to the file.
func nameTreeKeys(t *testing.T, catalog *writer.Dict) [][]byte {
	t.Helper()
	names, _ := catalog.Get("Names")
	dests, _ := names.(*writer.Dict).Get("Dests")
	array, _ := dests.(*writer.Dict).Get("Names")
	var keys [][]byte
	for i, o := range array.(writer.Array) {
		if i%2 == 0 {
			keys = append(keys, o.(writer.String).Bytes())
		}
	}
	return keys
}

// A name tree is searched by comparing the bytes of the keys, which for
// non-ASCII names are UTF-16BE: code points above U+FFFF are surrogate pairs
// and sort before U+E000 to U+FFFF, the opposite of their code point order.
func TestNameTreeIsSortedByTheBytesOfTheKeys(t *testing.T) {
	var dests []anchors.NamedDestination
	for _, name := range []string{"Ａ", "\U0001F600", "z", "é", "a", "\U00010000", "￿"} {
		dests = append(dests, anchors.NamedDestination{Name: name, Dest: writer.Array{}})
	}
	catalog := writer.NewDict()
	anchors.SetNameTree(catalog, dests)

	keys := nameTreeKeys(t, catalog)
	if len(keys) != len(dests) {
		t.Fatalf("name tree has %d keys, want %d", len(keys), len(dests))
	}
	for i := 1; i < len(keys); i++ {
		if bytes.Compare(keys[i-1], keys[i]) >= 0 {
			t.Errorf("key %d %x is not before key %d %x", i-1, keys[i-1], i, keys[i])
		}
	}
}

func TestNameTreeOfNothingChangesNothing(t *testing.T) {
	catalog := writer.NewDict()
	anchors.SetNameTree(catalog, nil)
	if _, ok := catalog.Get("Names"); ok {
		t.Error("an empty name tree set /Names")
	}
}
