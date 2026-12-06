package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestOneNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBBBB
        BBBBBBBBBB
        RRRRRRRR__
        RRRRRRRR__
    `, `
        <style>
            @page {
                size: 10px 4px;
                @note-area {
                    content: element(sidenotes, all-once);
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);

                &::note-call { color: red}
            }
        </style>
        <div>abc<span>de</span></div>`)
}

func TestSeveralNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBBBB______
        BBBBBBBBBB______
        BBBBBBBBBB______
        BBBBBBBBBB______
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
    `, `
        <style>
            @page {
                size: 16px 6px;
                @note-area {
                    content: element(sidenotes, all-once);
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);

                &::note-call { color: red}
            }
        </style>
        <div>abc<span>de</span>fgh<span>ij</span></div>`)
}

func TestInlineNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBBBBBBBBBBBBBB
        BBBBBBBBBBBBBBBBBBBB
        RRRRRRRRRRRRRRRR____
        RRRRRRRRRRRRRRRR____
    `, `
        <style>
            @page {
                size: 20px 4px;
                @note-area {
                    content: element(sidenotes, all-once);
                    font: 2px/1 testfont;
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: inline;
                position: note(sidenotes);

                &::note-call { color: red }
            }
        </style>
        <div>abc<span>de</span>fgh<span>ij</span></div>`)
}

func TestAbsoluteNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        ________________
        ________________
        ______RRRRRRRRRR
        ______RRRRRRRRRR
        ______RRRRRRRRRR
        ______RRRRRRRRRR
    `, `
        <style>
            @page {
                size: 16px 8px;
                @note-area {
                    content: element(sidenotes, all-once);
                    position: absolute;
                    bottom: 0;
                    right: 0;
                    width: calc(10 / 16 * 100%);
                }
            }
            div {
                color: red;
                font-family: testfont;
                font-size: 2px;
                line-height: 1;
            }
            span {
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>abc<span>de</span>fgh<span>ij</span></div>`)
}

func TestFloatLeftNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBBRRRRRRBB
        BBBBBBBBRRRRRRBB
        BBBBBBBBRRRRRRBB
        BBBBBBBBRRRRRRBB
    `, `
        <style>
            @page {
                size: 16px 4px;
                @note-area {
                    content: element(sidenotes, all-once);
                    float: left;
                    width: 50%;
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>abc<span>d</span>
          fgh<span>i</span></div>`)
}

func TestFloatRightNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        RRRRRRBBBBBBBBBB
        RRRRRRBBBBBBBBBB
        RRRRRRBBBBBBBBBB
        RRRRRRBBBBBBBBBB
    `, `
        <style>
            @page {
                size: 16px 4px;
                @note-area {
                    content: element(sidenotes, all-once);
                    float: right;
                    width: 50%;
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>abc<span>d</span>
          fgh<span>i</span></div>`)
}

func TestFloatLeftMarginNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        ________________________
        ________________________
        __BBBBBBBB______________
        __BBBBBBBB______________
        __BBBBBBBB__RRRRRRBB____
        __BBBBBBBB__RRRRRRBB____
        ____________RRRRRRBB____
        ____________RRRRRRBB____
        ____RRRRRRRRRR__________
        ____RRRRRRRRRR__________
        ________________________
        ________________________
        ________________________
        ________________________
    `, `
        <style>
            @page {
                size: 24px 14px;
                margin: 4px;
                @note-area {
                    content: element(sidenotes, all-once);
                    float: left;
                    margin: -2px 2px 2px -2px;
                    width: 50%;
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>abc<span>d</span>
          fgh<span>i</span>
          jklmn</div>`)
}

func TestFlexNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBBBBBBBBBB
        BBBBBBBBBBBBBBBB
        RRRRRRBBRRRRRRBB
        RRRRRRBBRRRRRRBB
    `, `
        <style>
            @page {
                size: 16px 4px;
                @note-area {
                    content: element(sidenotes, all-once);
                    display: flex;
                    flex-wrap: wrap;
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>abc<span>d</span>fgh<span>i</span></div>`)
}

func TestGridNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBB__BBBBBBBB
        BBBBBBBB__BBBBBBBB
        RRRRRRBBRRRRRRBB__
        RRRRRRBBRRRRRRBB__
    `, `
        <style>
            @page {
                size: 18px 4px;
                @note-area {
                    content: element(sidenotes, all-once);
                    display: grid;
                    grid-template-columns: 1fr 1fr;
                    gap: 2px;
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>abc<span>d</span>fgh<span>i</span></div>`)
}

func TestNextPageNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBB________
        BBBBBBBB________
        BBBBBBBB________
        BBBBBBBB________
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRBBRRRRRRBB
        RRRRRRBBRRRRRRBB
        ________________
        ________________
        ________________
        ________________
    `, `
        <style>
            @page {
                size: 16px 6px;
                @note-area {
                    content: element(sidenotes, all-once);
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>aaaaaaaa
          abc<span>d</span>fgh<span>i</span></div>`)
}

func TestNextPageSplitNote(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBB________
        BBBBBBBB________
        RRRRRRBB________
        RRRRRRBB________
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        BBBBBBBB________
        BBBBBBBB________
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRBB________
        RRRRRRBB________
    `, `
        <style>
            @page {
                size: 16px 6px;
                @note-area {
                    content: element(sidenotes, all-once);
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>abc<span>d</span>
          aaaaaaaa
          aaaaaaaa
          fgh<span>i</span></div>`)
}

func TestNextPageSplitNotFittedNote(t *testing.T) {
	t.Skip("not supported: a note that does not fit is not split on the next page")
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRBB________
        RRRRRRBB________
        BBBBBBBB________
        BBBBBBBB________
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRBB________
        RRRRRRBB________
        BBBBBBBB________
        BBBBBBBB________
        ________________
        ________________
        ________________
        ________________
    `, `
        <style>
            @page {
                size: 16px 6px;
                @note-area {
                    content: element(sidenotes, all-once);
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>
          aaaaaaaa
          aaaaaaaa
          abc<span>d</span>
          aaaaaaaa
          fgh<span>i</span></div>`)
}

func TestNextPageSplitNotFittedNote2(t *testing.T) {
	t.Skip("not supported: a note that does not fit is not split on the next page")
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        RRRRRRBB________
        RRRRRRBB________
        BBBBBBBB________
        BBBBBBBB________
        BBBBBBBB________
        BBBBBBBB________
        RRRRRRBB________
        RRRRRRBB________
    `, `
        <style>
            @page {
                size: 16px 6px;
                @note-area {
                    content: element(sidenotes, all-once);
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>
          aaaaaaaa
          aaaaaaaa
          abc<span>d</span>
          fgh<span>i</span></div>`)
}

func TestNextPageSplitNotFittedNote3(t *testing.T) {
	t.Skip("not supported: a note that does not fit is not split on the next page")
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        BBBBBBBB________
        BBBBBBBB________
        RRRRRRBB________
        RRRRRRBB________
        RRRRRRRRRRRRRRRR
        RRRRRRRRRRRRRRRR
        BBBBBBBB________
        BBBBBBBB________
        RRRRRRBB________
        RRRRRRBB________
        ________________
        ________________
    `, `
        <style>
            @page {
                size: 16px 6px;
                @note-area {
                    content: element(sidenotes, all-once);
                }
            }
            div {
                color: red;
                font: 2px/1 testfont;
            }
            span {
                color: blue;
                display: block;
                position: note(sidenotes);
            }
        </style>
        <div>abc<span>d</span>
          aaaaaaaa
          fgh<span>i</span></div>`)
}
