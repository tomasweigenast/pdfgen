package svg_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestFilterOffset(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____
        ____
        __BB
        __BB
    `, `
      <style>
        @page { size: 4px }
        svg { display: block }
      </style>
      <svg width="4px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <filter id="f"><feOffset dx="2" dy="2" /></filter>
        </defs>
        <rect width="2" height="2" fill="blue" filter="url(#f)" />
      </svg>
    `)
}

func TestFilterOffsetObjectBoundingBox(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____
        ____
        __BB
        __BB
    `, `
      <style>
        @page { size: 4px }
        svg { display: block }
      </style>
      <svg width="4px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <filter id="f" primitiveUnits="objectBoundingBox">
            <feOffset dx="1" dy="1" />
          </filter>
        </defs>
        <rect width="2" height="2" fill="blue" filter="url(#f)" />
      </svg>
    `)
}

func TestFilterBlendMultiply(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        RRRR
        RKKR
        RKKR
        RRRR
    `, `
      <style>
        @page { size: 4px }
        svg { display: block }
      </style>
      <svg width="4px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <filter id="f"><feBlend mode="multiply" /></filter>
        </defs>
        <rect width="4" height="4" fill="red" />
        <rect x="1" y="1" width="2" height="2" fill="lime" filter="url(#f)" />
      </svg>
    `)
}

func TestFilterUnknownPrimitiveIgnored(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BB__
        BB__
        ____
        ____
    `, `
      <style>
        @page { size: 4px }
        svg { display: block }
      </style>
      <svg width="4px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <filter id="f"><feGaussianBlur stdDeviation="3" /></filter>
        </defs>
        <rect width="2" height="2" fill="blue" filter="url(#f)" />
      </svg>
    `)
}
