package subset

import (
	"testing"
)

// nameKeyedCFF returns a name-keyed CFF table of three empty glyphs whose Top
// DICT is top followed by the CharStrings offset, or by charStrings itself
// when it is not negative.
func nameKeyedCFF(top []byte, charStrings int) []byte {
	header := []byte{1, 0, 4, 4}
	name := writeCFFIndex([][]byte{[]byte("Test")})
	dict := func(at int) []byte {
		return writeCFFIndex([][]byte{appendDictEntry(fixedInt(append([]byte(nil), top...), at), cffOpCharStrings)})
	}
	at := len(header) + len(name) + len(dict(0)) + 2 + 2
	if charStrings >= 0 {
		at = charStrings
	}
	out := append(header, name...)
	out = append(out, dict(at)...)
	out = append(out, 0, 0, 0, 0) // no strings, no global subroutines
	return append(out, writeCFFIndex([][]byte{{14}, {14}, {14}})...)
}

func TestBlankCFFRejectsMalformedTopDict(t *testing.T) {
	for name, table := range map[string][]byte{
		// A Private operator without its size and offset.
		"private without operands": nameKeyedCFF([]byte{cffOpPrivate}, -1),
		// CharStrings found at the Name INDEX, before the Top DICT.
		"charstrings before the top dict": nameKeyedCFF(nil, 4),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseCFFLayout(table); err != nil {
				t.Fatalf("the table should parse: %v", err)
			}
			if _, err := blankCFF(table); err == nil {
				t.Fatal("no error")
			}
		})
	}
}
