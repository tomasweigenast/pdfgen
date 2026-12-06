package svg_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestUnitsPx(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _RRRRRRR_
        _RRRRRRR_
        _RR___RR_
        _RR___RR_
        _RR___RR_
        _RRRRRRR_
        _RRRRRRR_
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <rect x="2px" y="2px" width="5px" height="5px"
              stroke-width="2px" stroke="red" fill="none" />
      </svg>
    `)
}

func TestUnitsEm(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _RRRRRRR_
        _RRRRRRR_
        _RR___RR_
        _RR___RR_
        _RR___RR_
        _RRRRRRR_
        _RRRRRRR_
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" font-size="1px"
           xmlns="http://www.w3.org/2000/svg">
        <rect x="2em" y="2em" width="5em" height="5em"
              stroke-width="2em" stroke="red" fill="none" />
      </svg>
    `)
}

func TestUnitsEx(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _RRRRRRR_
        _RRRRRRR_
        _RR___RR_
        _RR___RR_
        _RR___RR_
        _RRRRRRR_
        _RRRRRRR_
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" font-size="1px"
           xmlns="http://www.w3.org/2000/svg">
        <rect x="4ex" y="4ex" width="10ex" height="10ex"
              stroke-width="4ex" stroke="red" fill="none" />
      </svg>
    `)
}

func TestUnitsUnknown(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _RRRRRRR_
        _RR___RR_
        _RR___RR_
        _RR___RR_
        _RRRRRRR_
        _RRRRRRR_
        _________
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <rect x="2px" y="2unk" width="5px" height="5px"
              stroke-width="2px" stroke="red" fill="none" />
      </svg>
    `)
}

func TestUnitsPercentage(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ________
        ________
        ________
        ________
        ____BB__
        ____BB__
        ________
        ________
    `, `
      <style>
        @page { size: 8px }
        svg { display: block }
      </style>
      <svg width="8px" height="8px" xmlns="http://www.w3.org/2000/svg">
        <rect x="50%" y="50%" width="2" height="2" fill="blue" />
      </svg>
    `)
}

func TestUnitsPercentageAfterNestedSvg(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        RR______
        RR______
        ________
        ________
        ____BB__
        ____BB__
        ________
        ________
    `, `
      <style>
        @page { size: 8px }
        svg { display: block }
      </style>
      <svg width="8px" height="8px" xmlns="http://www.w3.org/2000/svg">
        <svg width="100%" height="100%" viewBox="0 0 4 4">
          <rect width="1" height="1" fill="red" />
        </svg>
        <rect x="50%" y="50%" width="2" height="2" fill="blue" />
      </svg>
    `)
}

func TestUnitsPercentageSiblingNestedSvg(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ________
        ________
        __RR____
        __RR____
        ____BB__
        ____BB__
        ________
        ________
    `, `
      <style>
        @page { size: 8px }
        svg { display: block }
      </style>
      <svg width="8px" height="8px" xmlns="http://www.w3.org/2000/svg">
        <svg x="25%" y="25%" width="1" height="1" overflow="visible">
          <rect width="2" height="2" fill="red" />
        </svg>
        <svg x="50%" y="50%" width="1" height="1" overflow="visible">
          <rect width="2" height="2" fill="blue" />
        </svg>
      </svg>
    `)
}
