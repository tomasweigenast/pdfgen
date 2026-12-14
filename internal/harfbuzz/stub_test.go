//go:build !cgo

package harfbuzz

import "testing"

func TestUnavailable(t *testing.T) {
	if Available() {
		t.Fatal("Available() with cgo disabled")
	}
	face, err := NewFace(nil, 0)
	if face != nil || err != ErrUnavailable {
		t.Fatalf("NewFace() = (%v, %v)", face, err)
	}
	font, err := NewFont(nil, 0, 0, nil)
	if font != nil || err != ErrUnavailable {
		t.Fatalf("NewFont() = (%v, %v)", font, err)
	}
	shaper, err := NewShaper()
	if shaper != nil || err != ErrUnavailable {
		t.Fatalf("NewShaper() = (%v, %v)", shaper, err)
	}
	subset, err := NewSubset(nil, nil, 0)
	if subset != nil || err != ErrUnavailable {
		t.Fatalf("NewSubset() = (%v, %v)", subset, err)
	}
	instance, err := NewSubsetInstance(nil, nil, 0, nil)
	if instance != nil || err != ErrUnavailable {
		t.Fatalf("NewSubsetInstance() = (%v, %v)", instance, err)
	}
}
