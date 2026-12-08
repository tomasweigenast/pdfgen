package svg_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestTextFill(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="0" y="1.5" font-family="testfont" font-size="2" fill="blue">
          ABC DEF
        </text>
      </svg>
    `)
}

func TestTextStroke(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _BBBBBBBBBBBB_______
        _BBBBBBBBBBBB_______
        _BBBBBBBBBBBB_______
        _BBBBBBBBBBBB_______
    `, `
      <style>
        @page { font-size: 1px; size: 20em 4em }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="2.5" font-family="testfont" font-size="2"
              fill="transparent" stroke="blue" stroke-width="1ex">
          A B C
        </text>
      </svg>
    `)
}

func TestTextX(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BB__BB_BBBB_________
        BB__BB_BBBB_________
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="0 4 7" y="1.5" font-family="testfont" font-size="2"
              fill="blue">
          ABCD
        </text>
      </svg>
    `)
}

func TestTextY(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        BBBBBBBBBB_____BBBBB__________
        BBBBBBBBBB_____BBBBB__________
        BBBBBBBBBB_____BBBBB__________
        BBBBBBBBBB_____BBBBB__________
        BBBBBBBBBB_____BBBBB__________
    `, `
      <style>
        @page { size: 30px 10px }
        svg { display: block }
      </style>
      <svg width="30px" height="10px" xmlns="http://www.w3.org/2000/svg">
        <text x="0" y="9 9 4 9 4" font-family="testfont" font-size="5"
              fill="blue">
          ABCDEF
        </text>
      </svg>
    `)
}

func TestTextXy(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        BBBBB__________BBBBB__________
        BBBBB__________BBBBB__________
        BBBBB__________BBBBB__________
        BBBBB__________BBBBB__________
        BBBBB__________BBBBB__________
    `, `
      <style>
        @page { size: 30px 10px }
        svg { display: block }
      </style>
      <svg width="30px" height="10px" xmlns="http://www.w3.org/2000/svg">
        <text x="0 10" y="9 4 9 4" font-family="testfont" font-size="5"
              fill="blue">
          ABCDE
        </text>
      </svg>
    `)
}

func TestTextDx(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BB__BB_BBBB_________
        BB__BB_BBBB_________
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text dx="0 2 1" y="1.5" font-family="testfont" font-size="2"
              fill="blue">
          ABCD
        </text>
      </svg>
    `)
}

func TestTextDy(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        BBBBBBBBBB_____BBBBB__________
        BBBBBBBBBB_____BBBBB__________
        BBBBBBBBBB_____BBBBB__________
        BBBBBBBBBB_____BBBBB__________
        BBBBBBBBBB_____BBBBB__________
    `, `
      <style>
        @page { size: 30px 10px }
        svg { display: block }
      </style>
      <svg width="30px" height="10px" xmlns="http://www.w3.org/2000/svg">
        <text x="0" dy="9 0 -5 5 -5" font-family="testfont" font-size="5"
              fill="blue">
          ABCDEF
        </text>
      </svg>
    `)
}

func TestTextDxDy(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        __________BBBBB_____BBBBBBBBBB
        BBBBB__________BBBBB__________
        BBBBB__________BBBBB__________
        BBBBB__________BBBBB__________
        BBBBB__________BBBBB__________
        BBBBB__________BBBBB__________
    `, `
      <style>
        @page { size: 30px 10px }
        svg { display: block }
      </style>
      <svg width="30px" height="10px" xmlns="http://www.w3.org/2000/svg">
        <text dx="0 5" dy="9 -5 5 -5" font-family="testfont" font-size="5"
              fill="blue">
          ABCDE
        </text>
      </svg>
    `)
}

func TestTextAnchorStart(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __BBBBBB____________
        __BBBBBB____________
        ____BBBBBB__________
        ____BBBBBB__________
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="1.5" font-family="testfont" font-size="2"
              fill="blue">
          ABC
        </text>
        <text x="4" y="3.5" font-family="testfont" font-size="2"
              fill="blue" text-anchor="start">
          ABC
        </text>
      </svg>
    `)
}

func TestTextAnchorMiddle(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _______BBBBBB_______
        _______BBBBBB_______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="1.5" font-family="testfont" font-size="2"
              fill="blue" text-anchor="middle">
          ABC
        </text>
      </svg>
    `)
}

func TestTextAnchorEnd(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____________BBBBBB__
        ____________BBBBBB__
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="18" y="1.5" font-family="testfont" font-size="2"
              fill="blue" text-anchor="end">
          ABC
        </text>
      </svg>
    `)
}

func TestTextDirectionRtlAnchorStart(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____________BBBBBB__
        ____________BBBBBB__
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" direction="rtl"
           xmlns="http://www.w3.org/2000/svg">
        <text x="18" y="1.5" font-family="testfont" font-size="2"
              fill="blue">
          ABC
        </text>
      </svg>
    `)
}

func TestTextDirectionRtlAnchorEnd(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __BBBBBB____________
        __BBBBBB____________
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="1.5" font-family="testfont" font-size="2"
              fill="blue" direction="rtl" text-anchor="end">
          ABC
        </text>
      </svg>
    `)
}

func TestTextTspan(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="10" font-family="testfont" font-size="2" fill="blue">
          <tspan x="0" y="1.5">ABC DEF</tspan>
        </text>
      </svg>
    `)
}

func TestTextTspanAnchorMiddle(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _______BBBBBB_______
        _______BBBBBB_______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="10" font-family="testfont" font-size="2" fill="blue">
          <tspan x="10" y="1.5" text-anchor="middle">ABC</tspan>
        </text>
      </svg>
    `)
}

func TestTextTspanAnchorEnd(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____________BBBBBB__
        ____________BBBBBB__
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="10" font-family="testfont" font-size="2" fill="blue">
          <tspan x="18" y="1.5" text-anchor="end">ABC</tspan>
        </text>
      </svg>
    `)
}

func TestTextAnchorMiddleTspan(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _______BBBBBB_______
        _______BBBBBB_______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="10" font-family="testfont" font-size="2" fill="blue"
              text-anchor="middle">
          <tspan x="10" y="1.5">ABC</tspan>
        </text>
      </svg>
    `)
}

func TestTextAnchorEndTspan(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____________BBBBBB__
        ____________BBBBBB__
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="10" font-family="testfont" font-size="2" fill="blue"
              text-anchor="end">
          <tspan x="18" y="1.5">ABC</tspan>
        </text>
      </svg>
    `)
}

func TestTextAnchorMiddleTspanHeadTail(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____BBBBRRRRRRBB____
        ____BBBBRRRRRRBB____
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="1.5" font-family="testfont" font-size="2" fill="blue"
              text-anchor="middle">
          AA<tspan fill="red">ABC</tspan>A
        </text>
      </svg>
    `)
}

func TestTextAnchorEndTspanHeadTail(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ______BBBBRRRRRRBB__
        ______BBBBRRRRRRBB__
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="18" y="1.5" font-family="testfont" font-size="2" fill="blue"
              text-anchor="end">
          AA<tspan fill="red">ABC</tspan>A
        </text>
      </svg>
    `)
}

func TestTextAnchorMiddleEndTspan(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ______BBBBBB________
        ______BBBBBB________
        ____________BBBBBB__
        ____________BBBBBB__
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="10" font-family="testfont" font-size="2" fill="blue">
          <tspan x="10" y="1.5" text-anchor="middle">ABC</tspan>
          <tspan x="18" y="3.5" text-anchor="end">ABC</tspan>
        </text>
      </svg>
    `)
}

func TestTextTspanAnchorNonText(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _______BBBBBB_______
        _______BBBBBB_______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" text-anchor="end"
           xmlns="http://www.w3.org/2000/svg">
        <text x="10" y="10" font-family="testfont" font-size="2" text-anchor="start">
          <tspan x="10" y="1.5" text-anchor="middle" fill="blue">ABC</tspan>
        </text>
      </svg>
    `)
}

func TestTextRotate(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __RR__RR__RR________
        __RR__RR__RR________
        BB__BB__BB__________
        BB__BB__BB__________
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="1.5" font-family="testfont" font-size="2" fill="red"
          letter-spacing="2">abc</text>
        <text x="2" y="1.5" font-family="testfont" font-size="2" fill="blue"
          rotate="180" letter-spacing="2">abc</text>
      </svg>
    `)
}

func TestTextTextLength(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __RRRRRR____________
        __RRRRRR____________
        __BB__BB__BB________
        __BB__BB__BB________
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="1.5" font-family="testfont" font-size="2" fill="red">
          abc
        </text>
        <text x="2" y="3.5" font-family="testfont" font-size="2" fill="blue"
          textLength="10">abc</text>
      </svg>
    `)
}

func TestTextLengthAdjustGlyphsOnly(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __RRRRRR____________
        __RRRRRR____________
        __BBBBBBBBBBBB______
        __BBBBBBBBBBBB______
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="1.5" font-family="testfont" font-size="2" fill="red">
          abc
        </text>
        <text x="2" y="3.5" font-family="testfont" font-size="2" fill="blue"
          textLength="12" lengthAdjust="spacingAndGlyphs">abc</text>
      </svg>
    `)
}

func TestTextFontFace(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <style>
            @font-face {
              font-family: "SVGFont";
              src: url(testfont.otf);
            }
          </style>
        </defs>
        <text x="0" y="1.5" font-family="SVGFont" font-size="2" fill="blue">
          ABC DEF
        </text>
      </svg>
    `)
}

func TestTextFontFaceCss(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <style>
            @font-face {
              font-family: "SVGFont";
              src: url(testfont.otf);
            }
            text { font-family: "SVGFont" }
          </style>
        </defs>
        <text x="0" y="1.5" font-size="2" fill="blue">
          ABC DEF
        </text>
      </svg>
    `)
}

func TestTextLengthAdjustSpacingAndGlyphs(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __RR_RR_RR__________
        __RR_RR_RR__________
        __BBBB__BBBB__BBBB__
        __BBBB__BBBB__BBBB__
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text x="2" y="1.5" font-family="testfont" font-size="2" fill="red"
          letter-spacing="1">abc</text>
        <text x="2" y="3.5" font-family="testfont" font-size="2" fill="blue"
          letter-spacing="1" textLength="16" lengthAdjust="spacingAndGlyphs">
          abc
        </text>
      </svg>
    `)
}

func TestFontShorthand(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="0" y="1.5" style="font: 2px 'testfont'" fill="blue">
          ABC DEF
        </text>
      </svg>
    `)
}

func TestFontShorthandInheritanceFromParent(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <g style="font: 2px testfont">
          <text x="0" y="1.5" fill="blue" font="bad">
            <tspan>ABC DEF</tspan>
          </text>
        </g>
      </svg>
    `)
}

func TestExplicitPropertiesOverrideParentShorthand(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <g font="  28px Times New Roman  ">
          <text x="0" y="1.5" font-size="2px" font-family="testfont" fill="blue">
            ABC DEF
          </text>
        </g>
      </svg>
    `)
}

func TestFontShorthandOverridesExplicitParentProperties(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <g font-size="18px" font-family="testfont">
          <text x="0" y="1.5" style="font: 2px testfont" fill="blue">
            ABC DEF
          </text>
        </g>
      </svg>
    `)
}

func TestChildFontShorthandOverridesParentShorthand(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <g font="   34px    sans   ">
          <text x="0" y="1.5" style="font: 2px    testfont" fill="blue">
            ABC DEF
          </text>
        </g>
      </svg>
    `)
}

func TestMixedExplicitAndShorthandAcrossLevels(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <g font-size="40px" font-family="sans-serif">
          <g style="font: 30px sans">
            <text x="0" y="1.5" font-size="2px" font-family="testfont" fill="blue">
              ABC DEF
            </text>
          </g>
        </g>
      </svg>
    `)
}

func TestTextFillOpacity(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ______
        _ssss_
        _ssss_
        _ssss_
        _ssss_
        ______
    `, `
      <style>
        @page { size: 6px 6px }
        svg { display: block }
      </style>
      <svg width="6px" height="6px" xmlns="http://www.w3.org/2000/svg">
        <text x="1" y="4" font="4px testfont" fill="red" opacity="0.5">
          A
        </text>
      </svg>
    `)
}

func TestEmojiTextSvg(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        zzzzz
        zzzzz
        zzzzz
        zzzzz
        zzzzz
    `, `
      <style>
        @page { size: 5px 5px }
        svg { display: block }
      </style>
      <svg viewBox="0 0 5 5">
        <text>🚀</text>
      </svg>
    `)
}

func TestEmojiBitmapTextSvg(t *testing.T) {
	testutil.AssertNoLogs(t)
	// The glyphs are drawn at the position of their letter, from the largest
	// bitmap of the font.
	testutil.AssertPixels(t, `
        ____BBBBGGGG
        ____BBBBGGGG
        ____BBBBGGGG
        ____BBBBGGGG
    `, `
      <style>
        @font-face { font-family: testemoji; src: url(testemoji-sbix.ttf) }
        @page { size: 12px 4px }
        body { margin: 0 }
        svg { display: block }
      </style>
      <svg width="12px" height="4px" viewBox="0 0 12 4">
        <text x="0" y="3.2" font-family="testemoji" font-size="4">AEF</text>
      </svg>
    `)
}

func TestEmojiVectorTextSvg(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____________
        ____________
        ____________
        ____________
        ____RRRRGGGG
        ____RRRRGGGG
        ____BBBB____
        ____BBBB____
    `, `
      <style>
        @font-face { font-family: testemoji; src: url(testemoji-svg.ttf) }
        @page { size: 12px 8px }
        body { margin: 0 }
        svg { display: block }
      </style>
      <svg width="12px" height="8px" viewBox="0 0 12 8">
        <text x="0" y="4" font-family="testemoji" font-size="4">AEF</text>
      </svg>
    `)
}

func TestTextFontFamily(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBB__BBBBBB______
        BBBBBB__BBBBBB______
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text x="0" y="1.5" font-size="2" fill="blue"
            style="font-family: 'unknown font' , 'testfont'">
          ABC DEF
        </text>
      </svg>
    `)
}

func TestEmojiCOLRTextSvg(t *testing.T) {
	testutil.AssertNoLogs(t)
	// The glyphs hang from the top of the line of their letter, whatever
	// the fill of the text.
	testutil.AssertPixels(t, `
        ________________
        KKKKRRRRGGBBRRRR
        KKKKRRRRGGBBRRRR
        KKKKBBBBGGBBRRRR
        KKKKBBBBGGBBGGBB
        KKKKBBBBGGBBGGBB
        ________________
        ________________
    `, `
      <style>
        @font-face { font-family: testemoji; src: url(testemoji-colr.ttf) }
        @page { size: 16px 8px }
        body { margin: 0 }
        svg { display: block }
      </style>
      <svg width="16px" height="8px" viewBox="0 0 16 8">
        <text x="0" y="5" font-family="testemoji" font-size="4" fill="blue">AEFG</text>
      </svg>
    `)
}

func TestTextAnchorEndTspanX(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____________BBBBBB__
        ____________BBBBBB__
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="2px" xmlns="http://www.w3.org/2000/svg">
        <text font-family="testfont" font-size="2" fill="blue" text-anchor="end">
          <tspan x="18" y="1.5" text-anchor="end">AB</tspan><tspan>C</tspan>
        </text>
      </svg>
    `)
}

func TestTextAnchorMultiline(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        _______BBBB_________
        _______BBBB_________
        _____BBBBBB_________
        _____BBBBBB_________
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text font-family="testfont" font-size="2" fill="blue" text-anchor="middle">
          <tspan x="10" y="1.5">ab</tspan>
          <tspan x="8" y="3.5">cde</tspan>
        </text>
      </svg>
    `)
}

func TestTextAnchorMultilineSmaller(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____BBBBBB__________
        ____BBBBBB__________
        ________BBBB________
        ________BBBB________
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text font-family="testfont" font-size="2" fill="blue" text-anchor="middle">
          <tspan x="8" y="1.5">cde</tspan>
          <tspan x="10" y="3.5">ab</tspan>
        </text>
      </svg>
    `)
}

func TestTextAnchorMultilineTextAfter(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        __BBBBBB____________
        __BBBBBB____________
        ________BBBBBB______
        ________BBBBBB______
    `, `
      <style>
        @page { size: 20px 4px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <text font-family="testfont" font-size="2" fill="blue">
          <tspan x="10" y="1.5" text-anchor="end">ab</tspan>c
          <tspan x="8" y="3.5">cde</tspan>
        </text>
      </svg>
    `)
}

func TestTextEmptyTspan(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ____________________
        ____________________
    `, `
      <style>
        @page { size: 20px 2px }
        svg { display: block }
      </style>
      <svg width="20px" height="4px" xmlns="http://www.w3.org/2000/svg">
        <tspan></tspan>
      </svg>
    `)
}
