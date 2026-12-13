package variants

import (
	"slices"
	"testing"
	"time"
)

func TestVariantNamesAndProperties(t *testing.T) {
	want := []struct {
		name string
		Properties
	}{
		{"pdf/a-1b", Properties{"1.4", true, "srgb", false, true, true}},
		{"pdf/a-2b", Properties{"1.7", true, "srgb", false, true, false}},
		{"pdf/a-3b", Properties{"1.7", true, "srgb", false, true, false}},
		{"pdf/a-2u", Properties{"1.7", true, "srgb", false, true, false}},
		{"pdf/a-3u", Properties{"1.7", true, "srgb", false, true, false}},
		{"pdf/a-4u", Properties{"2.0", true, "srgb", false, true, false}},
		{"pdf/a-1a", Properties{"1.4", true, "srgb", true, true, true}},
		{"pdf/a-2a", Properties{"1.7", true, "srgb", true, true, false}},
		{"pdf/a-3a", Properties{"1.7", true, "srgb", true, true, false}},
		{"pdf/a-4e", Properties{"2.0", true, "srgb", false, true, false}},
		{"pdf/a-4f", Properties{"2.0", true, "srgb", false, true, false}},
		{"pdf/ua-1", Properties{"1.7", false, "", true, false, false}},
		{"pdf/ua-2", Properties{"2.0", false, "", true, false, false}},
		{"pdf/x-1a", Properties{"1.4", true, "device-cmyk", false, false, true}},
		{"pdf/x-3", Properties{"1.4", true, "device-cmyk", false, false, true}},
		{"pdf/x-4", Properties{"1.6", true, "device-cmyk", false, false, false}},
		{"pdf/x-5g", Properties{"1.6", true, "device-cmyk", false, false, false}},
		{"debug", Properties{}},
	}
	var names []string
	for _, w := range want {
		names = append(names, w.name)
		v, ok := Lookup(w.name)
		if !ok {
			t.Errorf("no variant %s", w.name)
			continue
		}
		if v.Properties != w.Properties {
			t.Errorf("%s: properties %+v, want %+v", w.name, v.Properties, w.Properties)
		}
		if v.Apply == nil {
			t.Errorf("%s: no Apply", w.name)
		}
	}
	if got := Names(); !slices.Equal(got, names) {
		t.Errorf("Names() = %v, want %v", got, names)
	}
	if _, ok := Lookup("pdf/a-5"); ok {
		t.Error("unknown variant found")
	}
}

func TestDates(t *testing.T) {
	tests := []struct {
		offset   int
		w3c, pdf string
	}{
		{0, "2024-05-06T07:08:09+00:00", "D:20240506070809+00'00'"},
		{-3 * 3600, "2024-05-06T07:08:09-03:00", "D:20240506070809-03'00'"},
		{5*3600 + 1800, "2024-05-06T07:08:09+05:30", "D:20240506070809+05'30'"},
		{-(9*3600 + 1800), "2024-05-06T07:08:09-09:30", "D:20240506070809-09'30'"},
	}
	for _, tt := range tests {
		now := time.Date(2024, 5, 6, 7, 8, 9, 0, time.FixedZone("", tt.offset))
		if got := w3cDate(now); got != tt.w3c {
			t.Errorf("w3cDate = %q, want %q", got, tt.w3c)
		}
		if got := pdfDate(now); got != tt.pdf {
			t.Errorf("pdfDate = %q, want %q", got, tt.pdf)
		}
	}
}

func TestUUIDIsDerivedFromItsParts(t *testing.T) {
	a := uuid([]byte("ab"), []byte("c"))
	if again := uuid([]byte("ab"), []byte("c")); again != a {
		t.Errorf("uuid gives %q then %q for the same parts", a, again)
	}
	if other := uuid([]byte("a"), []byte("bc")); other == a {
		t.Error("parts with other boundaries give the same UUID")
	}
	if len(a) != 36 || a[14] != '4' || !slices.Contains([]byte("89ab"), a[19]) {
		t.Errorf("uuid() = %q, not shaped as a version 4 UUID", a)
	}
}
