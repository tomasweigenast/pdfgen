package subset

import (
	"errors"
	"testing"
	"time"
)

// cffFont returns a minimal font with CFF outlines: the tables of
// compositeFont with one empty glyph and a version 0.5 maxp, and table for
// CFF.
func cffFont(table []byte) []byte {
	tables, _, _ := readTables(compositeFont([][]uint16{nil}), 0)
	delete(tables, "glyf")
	delete(tables, "loca")
	tables["maxp"] = []byte{0, 0, 0x50, 0, 0, 1} // version 0.5, one glyph
	tables["CFF "] = table
	return writeSFNT(tagOTTO, tables)
}

// cffWithTopDict returns a CFF table whose Top DICT is top, with no strings.
func cffWithTopDict(top []byte) []byte {
	b := []byte{1, 0, 4, 1}
	b = append(b, writeCFFIndex([][]byte{[]byte("F")})...)
	b = append(b, writeCFFIndex([][]byte{top})...)
	return append(b, 0, 0, 0, 0) // String and Global Subrs INDEXes
}

func TestParseRejectsUnterminatedRealNumber(t *testing.T) {
	// A real number (operand 30) whose nibbles never reach 0xf.
	data := cffFont(cffWithTopDict([]byte{30, 0x12, 0x34}))
	done := make(chan error, 1)
	go func() {
		_, err := Parse(data, 0)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrUnsupported) || !errors.Is(err, errUnterminatedReal) {
			t.Errorf("Parse: %v, want an unsupported font with an unterminated real", err)
		}
	case <-time.After(timeLimit(10 * time.Second)):
		t.Fatal("parsing a DICT with an unterminated real number does not end")
	}
}

func TestScanDictReadsOperandsLikeTheFontParser(t *testing.T) {
	// 100 (one byte), 1000 (two bytes), -2.5e1 as a real, reserved byte 22,
	// then Private (size, offset) and FDArray (one operand).
	dict := []byte{239, 250, 124, 30, 0xE2, 0xA5, 0xB1, 0xFF, 22, 18, 12, 36}
	ops, err := scanDict(dict)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 2 || ops[0].op != 18 || ops[1].op != 256+36 {
		t.Fatalf("operators %+v", ops)
	}
	if got := ops[0].args; got[0] != 1000 || got[1] != -25 {
		t.Errorf("Private operands %v, want [1000 -25]", got)
	}
	if got := ops[1].args; len(got) != 1 || got[0] != 100 {
		t.Errorf("FDArray operands %v, want the 100 left on the stack", got)
	}
}

func TestCheckCFFRealNumbersFollowsPrivateDicts(t *testing.T) {
	// Private DICT of 3 bytes at an offset given in 4 bytes, after the
	// table head.
	top := []byte{139 + 3, 29, 0, 0, 0, 0, 18}
	top[5] = byte(len(cffWithTopDict(top)))
	b := append(cffWithTopDict(top), 30, 0x11, 0x11)
	if err := checkCFFRealNumbers(b); !errors.Is(err, errUnterminatedReal) {
		t.Errorf("unterminated real in the Private DICT: %v", err)
	}
	b[len(b)-1] = 0x1F
	if err := checkCFFRealNumbers(b); err != nil {
		t.Errorf("terminated real in the Private DICT: %v", err)
	}
}
