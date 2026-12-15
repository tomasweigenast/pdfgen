package syntax

import "testing"

func TestSerializeURLPreservesEscapedControlCharacters(t *testing.T) {
	nodes := ParseComponentValueList(`url(\1)`, false)
	if len(nodes) != 1 {
		t.Fatalf("got %d nodes; want 1", len(nodes))
	}

	serialized := Serialize(nodes)
	reparsed := ParseComponentValueList(serialized, false)
	if got := Serialize(reparsed); got != serialized {
		t.Fatalf("serialization changed after tokenizing %q: got %q", serialized, got)
	}

	want := "url(\\1 )"
	if serialized != want {
		t.Fatalf("got %q; want %q", serialized, want)
	}
}

// An at-keyword followed by a number must keep a separator, or the digits
// reparse as part of the keyword name.
func TestSerializeSeparatesAtKeywordFromPrelude(t *testing.T) {
	rules := ParseStylesheet(`@A/**/0;`, true, true)
	once := Serialize(rules)
	if got := ParseStylesheet(once, true, true)[0].(*AtRule).AtKeyword; got != "A" {
		t.Fatalf("%q reparsed with at-keyword %q; want A", once, got)
	}
}
