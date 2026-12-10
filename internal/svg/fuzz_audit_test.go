package svg

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// maxFuzzContent bounds the content stream a small document may produce.
const maxFuzzContent = 64 << 20

// drawForFuzz parses data and draws it on a fresh stream. A render error is
// returned as err; any other panic propagates, as it would be a bug.
func drawForFuzz(data []byte) (content []byte, doc *SVG, err error) {
	defer recoverError(&err)
	doc, err = Parse(data, "", Env{})
	if err != nil {
		return nil, nil, err
	}
	st := stream.New(stream.NewResources(nil), stream.Options{PageRectangle: [4]float64{0, 0, 100, 100}})
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(pointError); ok {
					return
				}
				panic(r)
			}
		}()
		doc.Draw(st, 100, 100, "")
	}()
	return st.Bytes(), doc, nil
}

// hugeNumbers reports whether the document may legitimately produce a
// non-finite operand: a number written as nan or inf, with an exponent, or
// with so many digits that arithmetic on it overflows. The content stream
// writes such operands as they are.
func hugeNumbers(data []byte) bool {
	lower := strings.ToLower(string(data))
	if strings.Contains(lower, "nan") || strings.Contains(lower, "inf") {
		return true
	}
	run := 0
	for i := 0; i < len(lower); i++ {
		c := lower[i]
		if c >= '0' && c <= '9' {
			if run++; run >= 8 {
				return true
			}
			if i > 0 && lower[i-1] == 'e' {
				return true
			}
			continue
		}
		if c == '+' || c == '-' {
			if i > 0 && lower[i-1] == 'e' && i+1 < len(lower) && lower[i+1] >= '0' && lower[i+1] <= '9' {
				return true
			}
		}
		if c != '.' {
			run = 0
		}
	}
	return false
}

// checkContent reports a content stream with non-finite numbers (unless
// finite is false), unbalanced graphics states or an unreasonable size.
func checkContent(content []byte, finite bool) error {
	if len(content) > maxFuzzContent {
		return fmt.Errorf("content stream of %d bytes", len(content))
	}
	depth := 0
	for _, tok := range bytes.Fields(content) {
		s := string(tok)
		switch s {
		case "q":
			depth++
		case "Q":
			depth--
			if depth < 0 {
				return fmt.Errorf("Q without q")
			}
		}
		l := strings.ToLower(s)
		if finite && (strings.Contains(l, "nan") || strings.Contains(l, "inf")) {
			return fmt.Errorf("non-finite operand %q", s)
		}
	}
	if depth != 0 {
		return fmt.Errorf("unbalanced q/Q: %d", depth)
	}
	return nil
}

func addSVGSeeds(f *testing.F) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="100" height="100" viewBox="0 0 100 100">`
	for _, body := range []string{
		`<path d="M10 10 L50 50 h20 v-10 Z m5 5 l1 1"/>`,
		`<path d="M10 10 a5 5 0 1 1 20 0 A0 5 0 00 5 5 a1e308 1e308 90 11 1e308 1e308"/>`,
		`<path d="M10-10-5-5.5.5.5 C1 2 3 4 5 6 S1 2 3 4 Q1 2 3 4 T5 6 z L1 1"/>`,
		`<path d="M0 0 L10 10 L20 0" stroke="red" stroke-dasharray="0.001 0.001" stroke-width="1e9" marker-mid="url(#m)"/><marker id="m" markerWidth="5" markerHeight="5"><path d="M0 0 L5 5" marker-end="url(#m2)"/></marker><marker id="m2"><circle r="2"/></marker>`,
		`<defs><pattern id="p" width="0.01" height="0.01" patternUnits="userSpaceOnUse"><rect width="1" height="1" fill="url(#p)"/></pattern></defs><rect width="100" height="100" fill="url(#p)"/>`,
		`<defs><linearGradient id="g" gradientTransform="matrix(0 0 0 0 0 0)" spreadMethod="repeat" x1="0" x2="0.00001"><stop offset="0" stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient><radialGradient id="r" r="0" spreadMethod="reflect"><stop offset="0"/><stop offset="1" stop-color="#fff"/></radialGradient></defs><rect width="100" height="100" fill="url(#g)" stroke="url(#r)"/>`,
		`<clipPath id="c" clip-path="url(#d)"><rect width="5" height="5"/></clipPath><clipPath id="d" clip-path="url(#c)"><rect width="5" height="5"/></clipPath><mask id="m" mask="url(#m)"><rect width="5" height="5"/></mask><rect width="9" height="9" clip-path="url(#c)" mask="url(#m)"/>`,
		`<filter id="f"><feOffset dx="1e308" dy="-1e308"/><feBlend mode="multiply"/></filter><rect width="9" height="9" filter="url(#f)"/>`,
		`<text x="1 2 3" y="4 5" dx="1e308 1e308" dy="nan" rotate="1 2 3" textLength="0" text-anchor="middle">hi<tspan x="5" textLength="0">there</tspan></text>`,
		`<defs><path id="tp" d="M0 0 L50 50"/></defs><text><textPath xlink:href="#tp" startOffset="1e308">path</textPath></text>`,
		`<rect width="nan" height="inf" rx="-1" ry="1e999"/><circle r="nan"/><ellipse rx="1e308" ry="1e308"/><line x2="inf"/><polyline points="1,2 3"/><polygon points="1 2 3 4 5 6"/>`,
	} {
		f.Add([]byte(head + body + `</svg>`))
	}
}

func FuzzDrawSVG(f *testing.F) {
	addSVGSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			t.Skip()
		}
		content, doc, err := drawForFuzz(data)
		if err != nil {
			return
		}
		if err := checkContent(content, !hugeNumbers(data)); err != nil {
			t.Fatalf("%v\n%s", err, content)
		}
		if doc.visited != nil && *doc.visited > doc.elements+maxExpandedNodes+1 {
			t.Fatalf("drew %d nodes of %d elements", *doc.visited, doc.elements)
		}
	})
}

func FuzzParsePath(f *testing.F) {
	for _, d := range []string{
		"M10 10 L50 50 h20 v-10 Z m5 5 l1 1", "M10-10-5-5.5.5.5", "M0 0 a1 1 0 00 1 1", "M0 0 a1 1 0 1110 10",
		"M0 0 z 5 5", "M0 0 a0 0 0 0 0 1 1 2 2 0 0 0 3 3", "M0 0 a1e308 1e308 0 0 1 1e308 1e308", "M0 0 a1 1 nan 0 1 1 1",
		"M0 0 T1 1 t2 2", "S1 1 2 2", "M 1e999 1e999 L -1e999 5", "M0 0 Q nan nan 1 1", "", "Z", "M", "M0 0 C1 2 3 4 5",
		"M0 0 A1e-320 1e-320 1e308 1 1 1e-320 1e-320",
	} {
		f.Add(d)
	}
	f.Fuzz(func(t *testing.T, d string) {
		if len(d) > 4096 || strings.ContainsAny(d, "\"<>&") {
			t.Skip()
		}
		doc := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><path d="` + d + `" stroke="red"/></svg>`
		content, parsed, err := drawForFuzz([]byte(doc))
		if err != nil {
			return
		}
		if err := checkContent(content, !hugeNumbers([]byte(d))); err != nil {
			t.Fatalf("%v\n%s", err, content)
		}
		for _, v := range parsed.tree.Children()[0].Vertices {
			for _, c := range v {
				if math.IsInf(c, 0) {
					t.Fatalf("infinite vertex %v", v)
				}
			}
		}
	})
}
