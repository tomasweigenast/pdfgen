package writer

import (
	"math"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func serialize(o Object) string { return string(appendObject(nil, o, false)) }

func TestRealFormatting(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "0"},
		{2, "2"},
		{2.3456, "2.3456"},
		{0.5, "0.5"},
		{-1.25, "-1.25"},
		{1e-7, "0"},
		{-1e-7, "0"},
		{5e-7, "0"},
		{4.9e-7, "0"},
		{-4.9e-7, "0"},
		{0.9999999, "1"},
		{-0.9999999, "-1"},
		{2.0000004, "2"},
		{-2.0000004, "-2"},
		{1e15 + 0.1, "1000000000000000.125"},
		{1e15 + 0.0000004, "1000000000000000"},
		{123456.7890123, "123456.789012"},
		{1e20, "100000000000000000000"},
		{0.1 + 0.2, "0.3"},
		{100.0000004, "100"},
		{0.999999999, "1"},
		{math.NaN(), "0"},
		{math.Inf(1), "340282346638528859811704183484516925440"},
		{math.Inf(-1), "-340282346638528859811704183484516925440"},
	}
	for _, tt := range tests {
		if got := serialize(Real(tt.in)); got != tt.want {
			t.Errorf("Real(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestScalarSerialization(t *testing.T) {
	tests := []struct {
		in   Object
		want string
	}{
		{Null{}, "null"},
		{nil, "null"},
		{Bool(true), "true"},
		{Bool(false), "false"},
		{Int(-42), "-42"},
		{Ref{Num: 7}, "7 0 R"},
		{Name("Type"), "/Type"},
		{Name("A B"), "/A#20B"},
		{Name("a/b#c"), "/a#2Fb#23c"},
		{Name("é"), "/#C3#A9"},
		{Array{Int(1), Real(2.5), Name("X"), Ref{3}, Array{}}, "[1 2.5 /X 3 0 R []]"},
		{Array{}, "[]"},
	}
	for _, tt := range tests {
		if got := serialize(tt.in); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestStringEncoding(t *testing.T) {
	tests := []struct {
		in   String
		want string
	}{
		{Text("abc"), "(abc)"},
		{Text("déf"), "<feff006400e90066>"},
		{Text("♡"), "<feff2661>"},
		{Text("😀"), "<feffd83dde00>"},
		{Text(`\abc`), `(\\abc)`},
		{Text("abc("), `(abc\()`},
		{Text("ab)c"), `(ab\)c)`},
		{Text(""), "()"},
		{Literal([]byte{0xff, 'a'}), "(\xffa)"},
		{Hex([]byte{0, 0xab, 0x0f}), "<00ab0f>"},
	}
	for _, tt := range tests {
		if got := serialize(tt.in); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestDictKeepsInsertionOrder(t *testing.T) {
	d := NewDict("Type", Name("Page"), "Parent", Ref{1}, "Count", 3)
	d.Set("Type", Name("Pages"))
	d.Set("MediaBox", Array{Int(0), Int(0), Real(10.5), Int(10)})
	want := "<</Type /Pages/Parent 1 0 R/Count 3/MediaBox [0 0 10.5 10]>>"
	if got := serialize(d); got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	d.Delete("Parent")
	d.Set("Parent", Ref{2})
	keys := d.Keys()
	wantKeys := []Name{"Type", "Count", "MediaBox", "Parent"}
	if len(keys) != len(wantKeys) {
		t.Fatalf("keys = %v, want %v", keys, wantKeys)
	}
	for i := range keys {
		if keys[i] != wantKeys[i] {
			t.Fatalf("keys = %v, want %v", keys, wantKeys)
		}
	}
}

func TestDictGetAndNil(t *testing.T) {
	var nilDict *Dict
	if _, ok := nilDict.Get("X"); ok || nilDict.Len() != 0 || nilDict.Keys() != nil {
		t.Error("nil dict should be empty")
	}
	if got := serialize(nilDict); got != "<<>>" {
		t.Errorf("nil dict = %q", got)
	}
	d := NewDict("A", nil)
	if v, ok := d.Get("A"); !ok || v != (Null{}) {
		t.Errorf("Get(A) = %v, %v", v, ok)
	}
}

func TestNestedDictionaryIsInline(t *testing.T) {
	d := NewDict("Resources", NewDict("Font", NewDict("F1", Ref{4})))
	want := "<</Resources <</Font <</F1 4 0 R>>>>>>"
	if got := serialize(d); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestStreamSerialization(t *testing.T) {
	s := &Stream{Dict: NewDict("Type", Name("XObject")), Data: []byte("0 0 5 5 re\nf")}
	want := "<</Type /XObject/Length 12>>\nstream\n0 0 5 5 re\nf\nendstream"
	if got := serialize(s); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := serialize(&Stream{}); got != "<</Length 0>>\nstream\n\nendstream" {
		t.Errorf("empty stream = %q", got)
	}
}

func TestStreamCompressionOverride(t *testing.T) {
	yes, no := true, false
	data := []byte("2 2 5 6 re\nf 2 2 5 6 re\nf")
	tests := []struct {
		name       string
		override   *bool
		defaultOn  bool
		compressed bool
	}{
		{"default off", nil, false, false},
		{"default on", nil, true, true},
		{"forced on", &yes, false, true},
		{"forced off", &no, true, false},
	}
	for _, tt := range tests {
		s := &Stream{Data: data, Compress: tt.override}
		out := string(s.appendTo(nil, tt.defaultOn))
		has := strings.Contains(out, "/Filter /FlateDecode")
		if has != tt.compressed {
			t.Errorf("%s: compressed = %v, want %v: %q", tt.name, has, tt.compressed, out)
		}
		if strings.Contains(out, "2 2 5 6 re") == tt.compressed {
			t.Errorf("%s: plain text visibility does not match compression", tt.name)
		}
	}
}

func TestCompressedStreamOverridesFilterKeepingPosition(t *testing.T) {
	yes := true
	s := &Stream{Dict: NewDict("Filter", Name("DCTDecode"), "Width", 1), Data: []byte("x"), Compress: &yes}
	out := string(s.appendTo(nil, false))
	if !strings.HasPrefix(out, "<</Filter /FlateDecode/Width 1/Length ") {
		t.Errorf("got %q", out)
	}
}

func TestAppendHelpers(t *testing.T) {
	buf := AppendReal([]byte("x "), 1.50)
	buf = append(buf, ' ')
	buf = Append(buf, Array{Int(1), Name("A"), nil})
	if got, want := string(buf), "x 1.5 [1 /A null]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRealNoTrailingPoint(t *testing.T) {
	for _, f := range []float64{1e-7, -1e-7, 0.9999999, -0.9999999, 2.0000004, 100.0000004, -3.0000003, 1e15 + 0.1, 123456.0000001} {
		got := string(AppendReal(nil, f))
		if strings.HasSuffix(got, ".") || got == "-0" || got == "" {
			t.Errorf("AppendReal(%v) = %q", f, got)
		}
		if want := string(AppendReal(nil, math.Round(f*1e6)/1e6)); math.Round(f*1e6) == math.Trunc(math.Round(f*1e6)/1e6)*1e6 && got != want {
			t.Errorf("AppendReal(%v) = %q, integer path gives %q", f, got, want)
		}
	}
}

func TestRealRoundsToIntegerPath(t *testing.T) {
	for n := int64(-1000); n <= 1000; n++ {
		want := strconv.FormatInt(n, 10)
		for _, d := range []float64{-4e-7, -1e-7, 1e-7, 4e-7} {
			f := float64(n) + d
			if got := string(AppendReal(nil, f)); got != want {
				t.Errorf("AppendReal(%v) = %q, want the integer path %q", f, got, want)
			}
		}
	}
}

func TestRealIsValidToken(t *testing.T) {
	// A PDF real cannot end in a point or be a negative zero, and it never
	// uses an exponent.
	valid := regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$`)
	vals := []float64{
		0, math.Copysign(0, -1),
		1e-7, -1e-7, 4.9e-7, -4.9e-7, 5e-7, -5e-7,
		0.9999999, -0.9999999, 2.0000004, -2.0000004,
		1e15 + 0.1, 123456.7890123, 0.266667,
		math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64,
		math.MaxFloat32, -math.MaxFloat32, math.MaxFloat64, -math.MaxFloat64,
		math.NaN(), math.Inf(1), math.Inf(-1),
	}
	for _, f := range vals {
		got := string(AppendReal(nil, f))
		if got == "-0" || strings.HasSuffix(got, ".") || !valid.MatchString(got) {
			t.Errorf("AppendReal(%v) = %q is not a valid PDF real token", f, got)
		}
	}
}

// TestRealOnlyStripsTrailingPoint checks that the formatter changes nothing
// except removing a trailing point and normalizing a negative zero: for any
// value, the result must equal the previous behavior (six decimals with
// trailing zeros stripped) unless that behavior ended in "." or "-0".
func TestRealOnlyStripsTrailingPoint(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		f := math.Float64frombits(r.Uint64())
		if math.IsNaN(f) || math.IsInf(f, 0) {
			continue
		}
		got := string(AppendReal(nil, f))
		trimmed := strings.TrimRight(string(strconv.AppendFloat(nil, f, 'f', 6, 64)), "0")
		if !strings.HasSuffix(trimmed, ".") {
			if got != trimmed {
				t.Fatalf("AppendReal(%v) = %q, want unchanged %q", f, got, trimmed)
			}
			continue
		}
		want := strings.TrimSuffix(trimmed, ".")
		if want == "-0" {
			want = "0"
		}
		if got != want {
			t.Fatalf("AppendReal(%v) = %q, want %q", f, got, want)
		}
	}
}

func BenchmarkAppendReal(b *testing.B) {
	vals := []float64{0, 12, 0.266667, -3.14159265, 1e-7, 2.0000004, 595.275591}
	buf := make([]byte, 0, 64)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf = AppendReal(buf[:0], vals[i%len(vals)])
	}
}
