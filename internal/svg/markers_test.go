package svg_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestMarkers(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle">
            <rect width="3" height="3" fill="red" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersContextPaint(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ___________
        _____BRR___
        _____RRR___
        _____RRR___
        ___________
        _____BRR___
        _____RRR___
        _____RRR___
        ___________
        _____BRR___
        _____RRR___
        _____RRR___
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle" markerUnits="userSpaceOnUse">
            <rect width="3" height="3" fill="context-stroke" />
            <rect width="1" height="1" fill="context-fill" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          fill="blue" stroke="red" stroke-width="0"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersNoDash(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        __RRRRRR___
        __RRRRRR___
    `, `
      <style>
        @page { size: 11px 3px }
        svg { display: block }
      </style>
      <svg width="11px" height="3px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="line" markerWidth="6" markerHeight="2"
                  markerUnits="userSpaceOnUse">
            <line x1="0" y1="1" x2="6" y2="1"
                  stroke="red" stroke-width="2" />
          </marker>
        </defs>
        <path
          d="M 2 1 h 6"
          stroke="red" stroke-width="0" stroke-dasharray="1"
          marker-start="url(#line)" />
      </svg>
    `)
}

func TestMarkersContextStrokeNoDash(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        __RRRRRR___
        __RRRRRR___
    `, `
      <style>
        @page { size: 11px 3px }
        svg { display: block }
      </style>
      <svg width="11px" height="3px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="line" markerWidth="6" markerHeight="2"
                  markerUnits="userSpaceOnUse">
            <line x1="0" y1="1" x2="6" y2="1"
                  stroke="context-stroke" stroke-width="2" />
          </marker>
        </defs>
        <path
          d="M 2 1 h 6"
          stroke="red" stroke-width="0" stroke-dasharray="1"
          marker-start="url(#line)" />
      </svg>
    `)
}

func TestMarkersViewbox(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ____RRR____
        ____RRR____
        ____RRR____
        ___________
        ____RRR____
        ____RRR____
        ____RRR____
        ___________
        ____RRR____
        ____RRR____
        ____RRR____
        ___________
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle" viewBox="-1 -1 3 3">
            <rect x="-10" y="-10" width="20" height="20" fill="red" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersSize(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ____BBR____
        ____BBR____
        ____RRR____
        ___________
        ____BBR____
        ____BBR____
        ____RRR____
        ___________
        ____BBR____
        ____BBR____
        ____RRR____
        ___________
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle"
                  refX="1" refY="1" markerWidth="3" markerHeight="3">
            <rect width="6" height="6" fill="red" />
            <rect width="2" height="2" fill="blue" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersViewboxSize(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ____RRR____
        ____RRR____
        ____RRR____
        ___________
        ____RRR____
        ____RRR____
        ____RRR____
        ___________
        ____RRR____
        ____RRR____
        ____RRR____
        ___________
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle" viewBox="-10 -10 6 6"
                  refX="-8" refY="-8" markerWidth="3" markerHeight="3">
            <rect x="-10" y="-10" width="6" height="6" fill="red" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersOverflow(t *testing.T) {
	testutil.AssertPixels(t, `
        ___________
        ____BBRR___
        ____BBRR___
        ____RRRR___
        ____RRRR___
        ____BBRR___
        ____BBRR___
        ____RRRR___
        ____RRRR___
        ____BBRR___
        ____BBRR___
        ____RRRR___
        ____RRRR___
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle" overflow="visible"
                  refX="1" refY="1" markerWidth="3" markerHeight="3">
            <rect width="4" height="4" fill="red" />
            <rect width="2" height="2" fill="blue" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersUserspace(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ___________
        _____R_____
        ___________
        ___________
        ___________
        _____R_____
        ___________
        ___________
        ___________
        _____R_____
        ___________
        ___________
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle" markerUnits="userSpaceOnUse">
            <rect width="1" height="1" fill="red" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          stroke-width="10"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersStrokeWidth(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle">
            <rect width="1" height="1" fill="red" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          stroke-width="3"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersViewboxStrokeWidth(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ____BRR____
        ____RRR____
        ____RRR____
        ___________
        ____BRR____
        ____RRR____
        ____RRR____
        ___________
        ____BRR____
        ____RRR____
        ____RRR____
        ___________
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle" viewBox="-1 -1 3 3"
                  markerWidth="1.5" markerHeight="1.5">
            <rect x="-10" y="-10" width="20" height="20" fill="red" />
            <rect x="-1" y="-1" width="1" height="1" fill="blue" />
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          stroke-width="2"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersText(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ___________
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
        ___________
        _____RRR___
        _____RRR___
        _____RRR___
    `, `
      <style>
        @page { size: 11px 13px }
        svg { display: block }
      </style>
      <svg width="11px" height="13px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <marker id="rectangle">
            <text fill="red" text-anchor="middle"
                  font="3px testfont" x="1.5" y="2.25">
              a
            </text>
          </marker>
        </defs>
        <path
          d="M 5 2 v 4 v 4"
          marker-start="url(#rectangle)"
          marker-mid="url(#rectangle)"
          marker-end="url(#rectangle)" />
      </svg>
    `)
}

func TestMarkersCurveDirection(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __________
        __________
        __RR______
        __RR______
        __RR______
        __RR______
        __________
        __________
        __________
        __________
    `, `
      <style>
        @page { size: 10px }
        svg { display: block }
      </style>
      <svg width="10px" height="10px" xmlns="http://www.w3.org/2000/svg">
        <marker id="rectangle" viewBox="0 0 4 2" refX="2" refY="1"
          markerUnits="userSpaceOnUse" markerWidth="4" markerHeight="2"
          orient="auto">
          <rect width="4" height="2" fill="red"/>
        </marker>
        <path d="M 3 4 C 3 8 3 8 8 8" fill="none"
          marker-start="url(#rectangle)"/>
      </svg>
    `)
}
