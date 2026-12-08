package svg_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestBoundingBoxRect(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBB
        BBBBR
        BBBRR
        BBRRR
        BRRRR
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <rect x="0" y="0" width="5" height="5" fill="url(#grad)" />
      </svg>
    `)
}

func TestBoundingBoxCircle(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __________
        __BBBBBB__
        _BBBBBBBz_
        _BBBBBBzR_
        _BBBBBzRR_
        _BBBBzRRR_
        _BBBzRRRR_
        _BBzRRRRR_
        __zRRRRR__
        __________
    `, `
      <style>
        @page { size: 10px }
        svg { display: block }
      </style>
      <svg width="10px" height="10px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <circle cx="5" cy="5" r="4" fill="url(#grad)" />
      </svg>
    `)
}

func TestBoundingBoxEllipse(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __________
        __BBBBBB__
        _BBBBBBBz_
        _BBBBBBzR_
        _BBBBBzRR_
        _BBBBzRRR_
        _BBBzRRRR_
        _BBzRRRRR_
        __zRRRRR__
        __________
    `, `
      <style>
        @page { size: 10px }
        svg { display: block }
      </style>
      <svg width="10px" height="10px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <ellipse cx="5" cy="5" rx="4" ry="4" fill="url(#grad)" />
      </svg>
    `)
}

func TestBoundingBoxLine(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BB___
        BBB__
        _BRR_
        __RRR
        ___RR
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="50%"></stop>
            <stop stop-color="red" offset="50%"></stop>
          </linearGradient>
        </defs>
        <line x1="0" y1="0" x2="5" y2="5"
              stroke-width="1" stroke="url(#grad)" />
      </svg>
    `)
}

func TestBoundingBoxPolygon(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBB
        BBBBR
        BBBRR
        BBRRR
        BRRRR
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <polygon points="0 0 0 5 5 5 5 0" fill="url(#grad)" />
      </svg>
    `)
}

func TestBoundingBoxPolyline(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBB
        BBBBR
        BBBRR
        BBRRR
        BRRRR
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <polyline points="0 0 0 5 5 5 5 0" fill="url(#grad)" />
      </svg>
    `)
}

func TestBoundingBoxText(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BB
        BR
    `, `
      <style>
        @page { size: 2px }
        svg { display: block }
      </style>
      <svg width="2px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="65%"></stop>
            <stop stop-color="red" offset="65%"></stop>
          </linearGradient>
        </defs>
        <text x="0" y="2" font-family="testfont" font-size="2" fill="url(#grad)">
          A
        </text>
      </svg>
    `)
}

func TestBoundingBoxPathHV(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBB
        BBBBR
        BBBRR
        BBRRR
        BRRRR
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <path d="m 5 0 v 5 h -5 V 0 H 5 z" fill="url(#grad)" />
      </svg>
    `)
}

func TestBoundingBoxPathL(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBB
        BBBBR
        BBBRR
        BBRRR
        BRRRR
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <path d="M 5 0 l 0 5 l -5 0 L 0 0 z" fill="url(#grad)" />
      </svg>
    `)
}

func TestBoundingBoxPathC(t *testing.T) {
	t.Skip("not supported: the bounding box of curves includes their control points")
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBB__
        BBR__
        _____
        BBB__
        BBR__
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <g fill="none" stroke="url(#grad)" stroke-width="2">
          <path d="M 0 1 C 0 1 1 1 3 1" />
          <path d="M 0 4 c 0 0 1 0 3 0" />
        </g>
      </svg>
    `)
}

func TestBoundingBoxPathS(t *testing.T) {
	t.Skip("not supported: the bounding box of curves includes their control points")
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBB__
        BBR__
        _____
        BBB__
        BBR__
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="grad" x1="0" y1="0" x2="1" y2="1"
            gradientUnits="objectBoundingBox">
            <stop stop-color="blue" offset="55%"></stop>
            <stop stop-color="red" offset="55%"></stop>
          </linearGradient>
        </defs>
        <g fill="none" stroke="url(#grad)" stroke-width="2">
          <path d="M 0 1 S 1 1 3 1" />
          <path d="M 0 4 s 1 0 3 0" />
        </g>
      </svg>
    `)
}

func TestSVGEmptySize(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBB__
        BBB__
        BBB__
        BBB__
        _____
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg xmlns="http://www.w3.org/2000/svg">
        <rect x="0" y="0" width="3" height="4" fill="blue" />
      </svg>
    `)
}

func TestBoundingBoxUseOpacity(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        sssss
        sssss
        sssss
        sssss
        sssss
    `, `
      <style>
        @page { size: 5px }
        svg { display: block }
      </style>
      <svg width="5px" height="5px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <rect id="rect" x="-10" y="-10" width="5" height="5" fill="red" />
        </defs>
        <use href="#rect" opacity="0.5" x="10" y="10" />
      </svg>
    `)
}

func TestBoundingBoxTextAnchor(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ________
        __tttt__
        __tttt__
        ________
        __tttt__
        __tttt__
        ________
        __tttt__
        __tttt__
        ________
    `, `
      <style>
        @page { size: 8px 10px }
        svg { display: block }
      </style>
      <svg width="8px" height="10px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="3" opacity="0.5" fill="lime"
              font-family="testfont" font-size="2" text-anchor="start">
          ab
        </text>
        <text x="4" y="6" opacity="0.5" fill="lime"
              font-family="testfont" font-size="2" text-anchor="middle">
          ab
        </text>
        <text x="6" y="9" opacity="0.5" fill="lime"
              font-family="testfont" font-size="2" text-anchor="end">
          ab
        </text>
      </svg>
    `)
}

func TestBoundingBoxTextAnchorTspan(t *testing.T) {
	for _, text := range []string{
		"ab",
		"<tspan>ab</tspan>",
		"<tspan><tspan>ab</tspan></tspan>",
		"a<tspan>b</tspan>",
		`<tspan x="4">ab</tspan>`,
		`<tspan y="3">ab</tspan>`,
	} {
		t.Run(text, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			testutil.AssertPixels(t, `
        ________
        __tttt__
        __tttt__
        ________
    `, `
      <style>
        @page { size: 8px 4px }
        svg { display: block }
      </style>
      <svg width="8px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="4" y="3" opacity="0.5" fill="lime"
              font-family="testfont" font-size="2" text-anchor="middle">
          `+text+`
        </text>
      </svg>
    `)
		})
	}
}
