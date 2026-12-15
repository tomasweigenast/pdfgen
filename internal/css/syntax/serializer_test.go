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

func TestSerializeAtRulePreludeDoesNotMergeWithKeyword(t *testing.T) {
	for _, input := range []string{"@A/**/0;", "@A/**/0/**/0/**/0", "@a/**/-b;", "@x/**/f();"} {
		once := Serialize(ParseStylesheet(input, true, true))
		if twice := Serialize(ParseStylesheet(once, true, true)); twice != once {
			t.Errorf("%q: %q became %q", input, once, twice)
		}
	}
}
