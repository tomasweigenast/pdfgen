package svg_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestVisibilityVisible(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _________
        __RRRRR__
        __RRRRR__
        __RRRRR__
        __RRRRR__
        __RRRRR__
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <rect visibility="visible"
              x="2" y="2" width="5" height="5" fill="red" />
      </svg>
    `)
}

func TestVisibilityHidden(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <rect visibility="hidden"
              x="2" y="2" width="5" height="5" fill="red" />
      </svg>
    `)
}

func TestVisibilityInheritHidden(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <g visibility="hidden">
          <rect x="2" y="2" width="5" height="5" fill="red" />
        </g>
      </svg>
    `)
}

func TestVisibilityInheritVisible(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _________
        __RRRRR__
        __RRRRR__
        __RRRRR__
        __RRRRR__
        __RRRRR__
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <g visibility="hidden">
          <rect visibility="visible"
                x="2" y="2" width="5" height="5" fill="red" />
        </g>
      </svg>
    `)
}

func TestDisplayInline(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _________
        __RRRRR__
        __RRRRR__
        __RRRRR__
        __RRRRR__
        __RRRRR__
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <rect display="inline"
              x="2" y="2" width="5" height="5" fill="red" />
      </svg>
    `)
}

func TestDisplayNone(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <rect display="none"
              x="2" y="2" width="5" height="5" fill="red" />
      </svg>
    `)
}

func TestDisplayInheritNone(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <g display="none">
          <rect x="2" y="2" width="5" height="5" fill="red" />
        </g>
      </svg>
    `)
}

func TestDisplayInheritInline(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
        _________
    `, `
      <style>
        @page { size: 9px }
        svg { display: block }
      </style>
      <svg width="9px" height="9px" xmlns="http://www.w3.org/2000/svg">
        <g display="none">
          <rect display="inline"
                x="2" y="2" width="5" height="5" fill="red" />
        </g>
      </svg>
    `)
}
