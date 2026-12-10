package svg

import (
	"fmt"
	"io"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// catchRenderError calls f and reports whether it failed with a
// renderError. Any other panic goes on.
func catchRenderError(f func()) (failed bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(renderError); !ok {
				panic(r)
			}
			failed = true
		}
	}()
	f()
	return false
}

// checkTree checks the links of the parsed tree and its index of ids
// against a walk of the tree.
func checkTree(t *testing.T, root *element) {
	t.Helper()
	order := 0
	var walk func(e *element, parent *element)
	walk = func(e *element, parent *element) {
		if e.parent != parent {
			t.Fatalf("<%s> has the wrong parent", e.Local)
		}
		if e.order != order {
			t.Fatalf("<%s> has order %d, want %d", e.Local, e.order, order)
		}
		if e.ids == nil {
			t.Fatalf("<%s> has no index of ids", e.Local)
		}
		order++
		for i, c := range e.children {
			if c.index != i {
				t.Fatalf("<%s> has index %d, want %d", c.Local, c.index, i)
			}
			walk(c, e)
		}
		if e.last != order-1 {
			t.Fatalf("<%s> has last %d, want %d", e.Local, e.last, order-1)
		}
	}
	walk(root, nil)

	// Each id is found exactly in the ancestors of its elements. The orders
	// checked above number the elements in document order, so the
	// descendants of e are the orders in (e.order, e.last]; prefix counts
	// of the elements holding an id answer each lookup in constant time,
	// which keeps the check linear for a bounded number of ids.
	const maxIDs = 32
	ids := []string{"", "missing"}
	seen := map[string]bool{"": true, "missing": true}
	root.iter(func(e *element) bool {
		if v, ok := e.get("id"); ok && !seen[v] && len(ids) < maxIDs {
			seen[v] = true
			ids = append(ids, v)
		}
		return true
	})
	for _, id := range ids {
		prefix := make([]int, order+1)
		root.iter(func(e *element) bool {
			if v, ok := e.get("id"); ok && v == id {
				prefix[e.order+1] = 1
			}
			return true
		})
		for i := 1; i <= order; i++ {
			prefix[i] += prefix[i-1]
		}
		root.iter(func(e *element) bool {
			want := prefix[e.last+1]-prefix[e.order+1] > 0
			if got := e.findID(id); got != want {
				t.Fatalf("<%s>.findID(%q) = %v, want %v", e.Local, id, got, want)
			}
			return true
		})
	}
}

// FuzzParseTree parses documents as XML trees, then as SVG documents that
// are drawn. Parsing either fails with an error or gives a consistent tree,
// and drawing leaves the graphics state of the stream balanced.
func FuzzParseTree(f *testing.F) {
	for _, seed := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="5" height="5"/></svg>`,
		`<?xml version="1.0" encoding="ISO-8859-1"?><svg xmlns="http://www.w3.org/2000/svg"><text>é</text></svg>`,
		`<!DOCTYPE svg [<!ENTITY a "aaaa"><!ENTITY b "&a;&a;">]><svg xmlns="http://www.w3.org/2000/svg"><text>&b;&a;</text></svg>`,
		`<!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/passwd">]><svg>&x;</svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><defs><g id="a"><rect id="b"/></g></defs><use xlink:href="#a"/><use href="#b" x="1"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><style>rect { fill: red } #a > g { stroke: blue !important }</style><g id="a"><g><rect/></g></g></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><style>@import "x.css"; rect{}</style></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><symbol id="s"><use href="#s"/></symbol><use href="#s"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1"><svg viewBox="1 2"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><clipPath id="c"><rect clip-path="url(#c)"/></clipPath><rect clip-path="url(#c)"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><g opacity=".5" transform="rotate(30 1 1) skewX(3)"><text x="1">a<!--c-->b<![CDATA[c]]></text></g></svg>`,
		`<svg a="1" a="2"/>`,
		`<svg xmlns:a="u" xmlns:b="u" a:x="1" b:x="2"/>`,
		"\xff\xfe<\x00s\x00v\x00g\x00/\x00>\x00",
		`<svg><g>`,
		`<svg/><svg/>`,
	} {
		f.Add([]byte(seed))
	}
	// Deeply nested ids, where checking the id index must stay fast.
	var nested strings.Builder
	nested.WriteString(`<svg xmlns="http://www.w3.org/2000/svg">`)
	for i := range 800 {
		fmt.Fprintf(&nested, `<g id="i%d">`, i)
	}
	nested.WriteString(strings.Repeat("</g>", 800) + "</svg>")
	f.Add([]byte(nested.String()))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<16 {
			return
		}
		root, err := parseXML(data)
		if err != nil {
			return
		}
		checkTree(t, root)
		env := Env{Logger: quietLogger}
		img, err := NewImage(data, "", env)
		if err != nil {
			return
		}
		s := stream.New(stream.NewResources(writer.Ref{Num: 1}), stream.Options{Logger: quietLogger})
		img.IntrinsicSize(1, 16)
		img.Draw(s, 100, 100, "")
		if b := stateBalance(s.Bytes()); b != 0 {
			t.Fatalf("q/Q balance after drawing is %d", b)
		}
	})
}

// FuzzParseTransform parses transform attributes. They either fail with a
// renderError or give a matrix that does not depend on the formatting of
// the list.
func FuzzParseTransform(f *testing.F) {
	for _, seed := range []string{
		"", "translate(10)", "translate(1,2) scale(3)", "rotate(45 10 10)", "rotate(1turn)",
		"skewX(30) skewY(1rad)", "skew(1 2)", "matrix(1 0 0 1 5 5)", "matrix(1 2 3 4 5 6 7)",
		"scaleX(2)scaleY(-1)", "translateY(1em)", "rotate()", "scale(1e400)", "rotate(1e309)",
		"translate(50%)", "skewX(90)", "rotate(-.5.5)", "matrix(1E2-3)",
	} {
		f.Add(seed, "")
		f.Add(seed, "1 2")
	}
	f.Fuzz(func(t *testing.T, value, origin string) {
		var m, spaced [6]float64
		if catchRenderError(func() {
			a, b, c, d, e, f := transform(value, origin, 16, 100).Values()
			m = [6]float64{a, b, c, d, e, f}
		}) {
			return
		}
		// White space and commas between values are equivalent.
		respaced := strings.NewReplacer(",", " , ", " ", "\t ").Replace(value)
		if catchRenderError(func() {
			a, b, c, d, e, f := transform(respaced, origin, 16, 100).Values()
			spaced = [6]float64{a, b, c, d, e, f}
		}) {
			t.Fatalf("%q fails, %q does not", respaced, value)
		}
		for i := range m {
			if m[i] != spaced[i] && !(math.IsNaN(m[i]) && math.IsNaN(spaced[i])) {
				t.Fatalf("%q gives %v, %q gives %v", value, m, respaced, spaced)
			}
		}
	})
}

// FuzzParseLength parses lengths and numbers. They either fail with a
// renderError or give a number, the number itself for plain numbers.
func FuzzParseLength(f *testing.F) {
	for _, seed := range []string{
		"", "1", " 1.5 ", "-1e3", "1_000", "1__0", "0x10", "inf", "nan", "١٢", "𝟏𝟐",
		"10px", "1in", "2em", "3rem", "4ex", "5%", "6q", "7Q", "1e400px", "--1", "1 2", "em", "%",
	} {
		f.Add(seed, 16.0, 100.0)
		f.Add(seed, math.NaN(), math.NaN())
	}
	f.Fuzz(func(t *testing.T, value string, fontSize, reference float64) {
		number, isNumber := parseFloat(value)
		var got float64
		if catchRenderError(func() { got = size(value, fontSize, reference) }) {
			if isNumber {
				t.Fatalf("number %q fails", value)
			}
			return
		}
		if isNumber && got != number && !(math.IsNaN(got) && math.IsNaN(number)) {
			t.Fatalf("size(%q) = %v, parseFloat gives %v", value, got, number)
		}
		if isNumber && !strings.ContainsFunc(value, func(r rune) bool { return r > 0x7f || r == '_' }) {
			if f, err := strconv.ParseFloat(strings.TrimFunc(value, isSpace), 64); err == nil && f != number && !(math.IsNaN(f) && math.IsNaN(number)) {
				t.Fatalf("parseFloat(%q) = %v, want %v", value, number, f)
			}
		}
		catchRenderError(func() { angle(value) })
		catchRenderError(func() { alphaValue(value) })
	})
}

// FuzzParseNumberList normalizes lists of numbers and points, as found in
// viewBox, points and preserveAspectRatio attributes. Normalizing is
// idempotent, splitting points always progresses, and the viewport
// computed from a viewBox fails with a renderError or, for a viewBox of
// moderate values, is finite.
func FuzzParseNumberList(f *testing.F) {
	for _, seed := range []string{
		"", "0 0 100 100", "0,0,100,100", " -1-2.5.5e-3E+2 ", "1e400 0 1 1", "0 0 0 0", "1 2",
		"nan 0 1 1", "1,,2", ".5.5.5", "1-.5-.5", "\t\n,",
	} {
		f.Add(seed, "xMidYMid meet")
		f.Add(seed, "none")
	}
	f.Fuzz(func(t *testing.T, list, aspectRatio string) {
		normalized := normalize(list)
		if again := normalize(normalized); again != normalized {
			t.Fatalf("normalize(%q) = %q, normalized again %q", list, normalized, again)
		}

		s := &SVG{innerWidth: 100, innerHeight: 100, innerDiagonal: 100}
		rest := normalized + " "
		for range len(rest) + 1 {
			if rest == "" {
				break
			}
			var next string
			stopped := false
			if catchRenderError(func() {
				defer func() {
					if r := recover(); r != nil {
						if _, ok := r.(pointError); !ok {
							panic(r)
						}
						stopped = true
					}
				}()
				_, _, next = point(s, rest, 16)
			}) {
				// An invalid coordinate ends the list, as a render error.
				break
			}
			if stopped {
				break
			}
			if len(next) >= len(rest) {
				t.Fatalf("point(%q) does not progress", rest)
			}
			rest = next
		}

		node := newNode(&element{Local: "svg", attrs: []attr{{"viewBox", list}, {"preserveAspectRatio", aspectRatio}}}, nil)
		s.tree = node
		catchRenderError(func() {
			sx, sy, tx, ty := preserveRatio(s, node, 16, 200, 100, nil)
			// A viewBox of moderate values gives a finite transformation:
			// zero sizes keep a scale of 1 instead of dividing by zero.
			box := node.Viewbox()
			for _, v := range box {
				if math.IsNaN(v) || math.Abs(v) > 1e100 {
					return
				}
			}
			if len(box) != 4 || (box[2] != 0 && math.Abs(box[2]) < 1e-100) || (box[3] != 0 && math.Abs(box[3]) < 1e-100) {
				return
			}
			for _, v := range []float64{sx, sy, tx, ty} {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatalf("viewBox %q with %q gives %v %v %v %v", list, aspectRatio, sx, sy, tx, ty)
				}
			}
		})
	})
}
