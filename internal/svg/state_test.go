package svg

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// stateBalance returns the number of "q" operators of a content stream
// minus its number of "Q" operators.
func stateBalance(content []byte) int {
	balance := 0
	for _, f := range bytes.Fields(content) {
		switch string(f) {
		case "q":
			balance++
		case "Q":
			balance--
		}
	}
	return balance
}

func newTestStream() *stream.Stream {
	return stream.New(stream.NewResources(writer.Ref{Num: 1}), stream.Options{})
}

// A document whose drawing stops half way leaves the graphics state of the
// stream as it found it, so that what is drawn after it is not clipped or
// transformed by the part of the document that was drawn.
func TestFailedDrawingRestoresTheGraphicsState(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	for name, svg := range map[string]string{
		"nested too deeply": head + `<g transform="scale(2)">` + strings.Repeat(`<g clip-path="url(#c)">`, 1000) +
			strings.Repeat(`</g>`, 1000) + `</g><clipPath id="c"><rect width="1" height="1"/></clipPath></svg>`,
		"too many nodes": head + `<defs><rect id="l0" width="1" height="1"/>` + useLevels(12) +
			`</defs><g transform="scale(2)" opacity=".5"><use href="#l12"/></g></svg>`,
		"invalid viewBox in nested svg": head + `<g transform="scale(2)"><svg width="1" height="1" viewBox="1 2"/></g></svg>`,
	} {
		t.Run(name, func(t *testing.T) {
			img, err := NewImage([]byte(svg), "", Env{})
			if err != nil {
				t.Fatal(err)
			}
			s := newTestStream()
			img.Draw(s, 100, 100, "")
			if b := stateBalance(s.Bytes()); b != 0 {
				t.Errorf("q/Q balance after a failed drawing is %d, want 0", b)
			}
		})
	}
}

// useLevels returns groups l1…ln of ten use elements each referencing the
// group of the previous level.
func useLevels(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, `<g id="l%d">`, i)
		for range 10 {
			fmt.Fprintf(&b, `<use href="#l%d"/>`, i-1)
		}
		b.WriteString(`</g>`)
	}
	return b.String()
}

// A drawing that fails leaves the document as it found it: an image drawn
// again draws the same content.
func TestFailedDrawingDoesNotChangeTheNextDrawing(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	for name, svg := range map[string]string{
		"symbol measured by a use element": head + `<symbol id="s"><rect width="5" height="5" fill="red"/>` +
			`<use href="#s"/></symbol><use href="#s"/></svg>`,
		"svg measured as a group": head + `<svg id="n"><rect width="5" height="5" fill="red"/><use href="#n"/></svg></svg>`,
		"clip path drawn as a group": head + `<clipPath id="c"><rect width="5" height="5" fill="red"/>` +
			`<rect width="5" height="5" clip-path="url(#c)"/></clipPath><rect width="9" height="9" clip-path="url(#c)"/></svg>`,
	} {
		t.Run(name, func(t *testing.T) {
			img, err := NewImage([]byte(svg), "", Env{})
			if err != nil {
				t.Fatal(err)
			}
			first, second := newTestStream(), newTestStream()
			img.Draw(first, 100, 100, "")
			img.Draw(second, 100, 100, "")
			if !bytes.Equal(first.Bytes(), second.Bytes()) {
				t.Errorf("second drawing differs:\n%s\n---\n%s", first.Bytes(), second.Bytes())
			}
		})
	}
}

// A symbol drawn by a use element is not drawn on its own, by the same
// drawing or by the next ones: symbols are only rendered when referenced.
// SVG 2 §5.5.
func TestSymbolUsedOutsideDefsIsNotDrawnAgain(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`
	for name, svg := range map[string]string{
		"symbol before":     head + `<symbol id="s"><rect width="5" height="5" fill="red"/></symbol><use href="#s" x="50"/></svg>`,
		"symbol after":      head + `<use href="#s" x="50"/><symbol id="s"><rect width="5" height="5" fill="red"/></symbol></svg>`,
		"sized use":         head + `<use href="#s" x="50" width="9" height="9"/><symbol id="s"><rect width="5" height="5" fill="red"/></symbol></svg>`,
		"nested uses":       head + `<symbol id="t"><use href="#s"/></symbol><symbol id="s"><rect width="5" height="5" fill="red"/></symbol><use href="#t" x="50"/><use href="#s" x="20"/></svg>`,
		"use of use target": head + `<use href="#s" x="50"/><use href="#s" x="20"/><symbol id="s"><rect width="5" height="5" fill="red"/></symbol></svg>`,
	} {
		t.Run(name, func(t *testing.T) {
			img, err := NewImage([]byte(svg), "", Env{})
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Count(svg, `<use`)
			if name == "nested uses" {
				want = 2
			}
			for i := range 2 {
				s := newTestStream()
				img.Draw(s, 100, 100, "")
				if got := bytes.Count(s.Bytes(), []byte("0 0 5 5 re\nf")); got != want {
					t.Errorf("drawing %d draws %d rectangles, want %d:\n%s", i+1, got, want, s.Bytes())
				}
			}
		})
	}
}
