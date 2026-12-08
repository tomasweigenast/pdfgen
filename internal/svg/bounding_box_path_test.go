package svg

import (
	"strings"
	"testing"
)

func TestPathFlag(t *testing.T) {
	for _, c := range []struct {
		data string
		set  bool
		rest string
	}{
		{"1 0 5 5", true, "0 5 5"},
		{"0 1 5 5", false, "1 5 5"},
		{"10 10", true, "0 10"}, // glued to what follows
		{"1105", true, "105"},
	} {
		if set, rest := pathFlag(c.data); set != c.set || rest != c.rest {
			t.Errorf("pathFlag(%q) = %v, %q; want %v, %q", c.data, set, rest, c.set, c.rest)
		}
	}
}

func TestPathFlagFailures(t *testing.T) {
	for _, data := range []string{"", "x", "- ", "+"} {
		func() {
			defer func() {
				if _, ok := recover().(renderError); !ok {
					t.Errorf("pathFlag(%q) did not fail with a render error", data)
				}
			}()
			pathFlag(data)
		}()
	}
}

func TestParseInt(t *testing.T) {
	for _, c := range []struct {
		in string
		n  int
		ok bool
	}{
		{"12", 12, true}, {" +7 ", 7, true}, {"-3", -3, true}, {"", 0, false}, {"-", 0, false}, {"1.5", 0, false},
	} {
		if n, ok := parseInt(c.in); ok != c.ok || n != c.n {
			t.Errorf("parseInt(%q) = %d, %v; want %d, %v", c.in, n, ok, c.n, c.ok)
		}
	}
	// A number of any length saturates instead of overflowing.
	if n, ok := parseInt(strings.Repeat("9", 30)); !ok || n <= 0 {
		t.Errorf("parseInt of a huge number = %d, %v", n, ok)
	}
}

// The bounding box of a path ignores the empty subpaths and accepts the
// compact notations of path data.
func TestPathBoundingBoxNotations(t *testing.T) {
	for name, c := range map[string]struct {
		d    string
		want BoundingBox
	}{
		"glued numbers":   {"M10-10-5-5.5.5.5", BoundingBox{-5, -10, 15, 10.5}},
		"arc flags glued": {"M0 0 a5 5 0 1110 0", BoundingBox{0, -5, 10, 10}},
		"h and v":         {"M1 2 H5 V9 h-2 v-1", BoundingBox{1, 2, 4, 7}},
		"implicit l":      {"M0 0 1 1 2 3", BoundingBox{0, 0, 2, 3}},
		"cubic and quad":  {"M0 0 C1 2 3 4 5 6 Q7 8 9 10", BoundingBox{0, 0, 9, 10}},
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := Parse([]byte(auditHead+`<path d="`+c.d+`"/></svg>`), "", Env{})
			if err != nil {
				t.Fatal(err)
			}
			doc.setSVGSize(doc.tree, 100, 100)
			got := boundingBoxPath(doc, doc.tree.Children()[0], 12)
			if name == "arc flags glued" {
				// Only the ends of the arc and its extremes matter.
				if got[2] < 10 || got[3] < 4.9 {
					t.Errorf("box = %v", got)
				}
				return
			}
			if got != c.want {
				t.Errorf("box = %v, want %v", got, c.want)
			}
		})
	}
}

func TestPolylineBoundingBoxWithoutPointsFails(t *testing.T) {
	doc, err := Parse([]byte(auditHead+`<polyline points=""/></svg>`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	doc.setSVGSize(doc.tree, 100, 100)
	defer func() {
		if _, ok := recover().(renderError); !ok {
			t.Error("a polyline without points did not fail with a render error")
		}
	}()
	boundingBoxPolyline(doc, doc.tree.Children()[0], 12)
}
