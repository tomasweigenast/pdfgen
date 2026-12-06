package svg_test

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

const defsSVG = `
<svg width="10px" height="10px" xmlns="http://www.w3.org/2000/svg">
  <defs>
    <rect id="rectangle" width="5" height="2" fill="red" />
    <symbol id="square">
      <rect width="2" height="2" fill="blue" />
    </symbol>
  </defs>
  <use href="#rectangle" />
  <use href="#square" x="3" y="3" />
  <use href="#rectangle" x="5" y="6" />
</svg>
`

const defsStyle = `
<style>
  @page { size: 10px }
  svg, img { display: block }
</style>
`

const defsResult = `
  RRRRR_____
  RRRRR_____
  __________
  ___BB_____
  ___BB_____
  __________
  _____RRRRR
  _____RRRRR
  __________
  __________
`

func TestUse(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, defsResult, defsStyle+defsSVG)
}

func TestUseBase64(t *testing.T) {
	testutil.AssertNoLogs(t)
	base64SVG := base64.StdEncoding.EncodeToString([]byte(defsSVG))
	testutil.AssertPixels(t, defsResult, fmt.Sprintf(`%s<img src="data:image/svg+xml;base64,%s"/>`, defsStyle, base64SVG))
}

func TestUseSymbolColor(t *testing.T) {
	testutil.AssertNoLogs(t)
	svg := strings.ReplaceAll(defsSVG, `fill="blue"`, ``)
	svg = strings.ReplaceAll(svg, `href="#square"`, `href="#square" fill="blue"`)
	testutil.AssertPixels(t, defsResult, defsStyle+svg)
}

func TestUseContextPaint(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        RRBB__GGMM
        RRBB__GGMM
    `, `
      <style>
        @page { size: 10px 2px }
        svg { display: block }
      </style>
      <svg width="10px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <g id="rectangle" stroke="none">
            <rect width="2" height="2" fill="context-fill" />
            <rect x="2" width="2" height="2" fill="context-stroke" />
          </g>
        </defs>
        <use href="#rectangle" fill="red" stroke="blue" />
        <use href="#rectangle" x="6" fill="lime" stroke="magenta" />
      </svg>
    `)
}
