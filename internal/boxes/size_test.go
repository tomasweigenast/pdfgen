package boxes_test

import (
	"reflect"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// The sizes of the boxes are pinned on 64-bit platforms, where they decide
// how much memory a large document keeps: the fields that few boxes set are
// kept apart, so that TextBox and BlockBox fit the 448-byte allocation size
// class and LineBox and TableCellBox the 512-byte one. The alignment of the fields is
// different on 32-bit platforms, so the sizes are not pinned there.
func TestBoxSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skipf("box sizes are pinned for 64-bit platforms, running on %s", runtime.GOARCH)
	}
	for _, tt := range []struct {
		name string
		size uintptr
		want uintptr
	}{
		{"BoxFields", unsafe.Sizeof(boxes.BoxFields{}), 416},
		{"ParentFields", unsafe.Sizeof(boxes.ParentFields{}), 440},
		{"BlockBox", unsafe.Sizeof(boxes.BlockBox{}), 448},
		{"LineBox", unsafe.Sizeof(boxes.LineBox{}), 512},
		{"InlineBox", unsafe.Sizeof(boxes.InlineBox{}), 440},
		{"InlineBlockBox", unsafe.Sizeof(boxes.InlineBlockBox{}), 440},
		{"TextBox", unsafe.Sizeof(boxes.TextBox{}), 448},
		{"TableCellBox", unsafe.Sizeof(boxes.TableCellBox{}), 512},
	} {
		if tt.size != tt.want {
			t.Errorf("%s size = %d bytes, want %d", tt.name, tt.size, tt.want)
		}
	}
}

// The one-byte fields of a box are declared together, so that they do not
// add padding between the larger fields around them.
func TestBoxFieldsPackOneByteFields(t *testing.T) {
	typ := reflect.TypeOf(boxes.BoxFields{})
	prev := -1
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.Type.Size() != 1 {
			continue
		}
		if prev >= 0 && int(f.Offset) != prev+1 {
			t.Errorf("%s is at offset %d, not right after offset %d: keep the one-byte fields together", f.Name, f.Offset, prev)
		}
		prev = int(f.Offset)
	}
}
