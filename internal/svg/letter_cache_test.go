package svg_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/svg"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// Letters whose shape a drawing keeps are drawn as the letters it lays out
// again: the PDF is the same, byte for byte, with no shape kept.
func TestCachedLettersDrawLikeLettersLaidOutAgain(t *testing.T) {
	saturated := strings.Builder{}
	for i := range 300 {
		fmt.Fprintf(&saturated, `<text x="%d" y="%d" font-size="%.4f">aa%d a</text>`, i%50, i%40, 2+float64(i)/1024, i%7)
	}
	redrawn := `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10">` +
		`<text x="0" y="5" font-size="3">abba <tspan font-weight="bold">abba</tspan></text></svg>`
	redrawn = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(redrawn))
	for name, body := range map[string]string{
		"styles": `<text x="1" y="5" font-size="4">aaa <tspan font-weight="bold">aaa</tspan>
			<tspan font-weight="700" fill="red">aaa</tspan> <tspan font-style="italic">aaa</tspan>
			<tspan font-size="5">aaa</tspan> <tspan font-family="serif">aaa</tspan></text>`,
		"positions": `<text x="1 3 5" y="5 6" dx="0 1" dy="1 -1" rotate="10 20 30" font-size="4">abab abab</text>`,
		"rtl": `<text x="40" y="10" font-size="6" direction="rtl">שלום שלום <tspan direction="ltr">ab ab</tspan> مرحبا مرحبا</text>
			<text x="1" y="20" font-size="6">abc <tspan direction="rtl">אבא אבא</tspan></text>`,
		"text length": `<text x="1" y="5" font-size="4" textLength="60">aaaa bbbb</text>
			<text x="1" y="15" font-size="4" textLength="60" lengthAdjust="spacingAndGlyphs">aaaa bbbb</text>
			<text x="1" y="25" font-size="4" letter-spacing="2">aaaa bbbb</text>`,
		"blanks and tiny sizes": `<text x="1" y="5" font-size="4" xml:space="preserve">a  a	a  a</text>
			<text x="1" y="15" font-size="0.001">a a a</text><text x="1" y="25" font-size="0.001">a a a</text>
			<text x="1" y="35" font-size="4">a a a</text>`,
		"use": `<defs><text id="t" font-size="4">abab</text></defs>` +
			strings.Repeat(`<use href="#t" x="3" y="5"/><use href="#t" x="3" y="15" fill="red"/>`, 5),
		"emoji": `<style>@font-face { font-family: svgemoji; src: url(testemoji-svg.ttf) }
			@font-face { font-family: bitmapemoji; src: url(testemoji-sbix.ttf) }
			@font-face { font-family: colremoji; src: url(testemoji-colr.ttf) }</style>
			<text x="0" y="5" font-family="svgemoji" font-size="4">AEFAEF EE</text>
			<text x="0" y="15" font-family="bitmapemoji" font-size="4">AEFAEF EE</text>
			<text x="0" y="25" font-family="colremoji" font-size="4" fill="blue">AEFGAEFG EE</text>`,
		"saturated": saturated.String(),
		"redrawn":   `<image href="` + redrawn + `" width="20" height="10"/><image href="` + redrawn + `" y="10" width="20" height="10"/>`,
	} {
		t.Run(name, func(t *testing.T) {
			html := `<style>@page { size: 100px 50px } body { margin: 0 } svg { display: block }</style>
				<svg xmlns="http://www.w3.org/2000/svg" width="100" height="50">` + body + `</svg>`
			cached := rendertest.PDF(t, html)
			if !bytes.Contains(cached, []byte("TJ")) {
				t.Fatal("no text is drawn")
			}
			restore := svg.SetMaxCachedLetters(0)
			defer restore()
			if uncached := rendertest.PDF(t, html); !bytes.Equal(cached, uncached) {
				t.Error("the PDF differs when no letter shape is kept")
			}
		})
	}
}
