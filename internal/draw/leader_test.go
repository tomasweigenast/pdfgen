package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestLeaderSimple(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR__BBBBBBBB__BB
		RR__BBBBBBBB__BB
		RRRR__BBBB__BBBB
		RRRR__BBBB__BBBB
		RR__BBBB__BBBBBB
		RR__BBBB__BBBBBB
	`, `
		  <style>
		    @page {
		      size: 16px 6px;
		    }
		    body {
		      color: red;
		      counter-reset: count;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: ' ' leader(dotted) ' ' counter(count, lower-roman);
		      counter-increment: count;
		    }
		  </style>
		  <div>a</div>
		  <div>bb</div>
		  <div>c</div>
	`)
}

func TestLeaderTooLong(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RRRRRRRRRR______
		RRRRRRRRRR______
		BBBBBBBBBBBB__BB
		BBBBBBBBBBBB__BB
		RR__RR__RR__RR__
		RR__RR__RR__RR__
		RR__RR__RR______
		RR__RR__RR______
		BBBBBBBBBB__BBBB
		BBBBBBBBBB__BBBB
		RR__RR__RR__RR__
		RR__RR__RR__RR__
		RR__BBBB__BBBBBB
		RR__BBBB__BBBBBB
	`, `
		  <style>
		    @page {
		      size: 16px 14px;
		    }
		    body {
		      color: red;
		      counter-reset: count;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: ' ' leader(dotted) ' ' counter(count, lower-roman);
		      counter-increment: count;
		    }
		  </style>
		  <div>aaaaa</div>
		  <div>a a a a a a a</div>
		  <div>a a a a a</div>
	`)
}

func TestLeaderAlone(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RRBBBBBBBBBBBBBB
		RRBBBBBBBBBBBBBB
	`, `
		  <style>
		    @page {
		      size: 16px 2px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: leader(dotted);
		    }
		  </style>
		  <div>a</div>
	`)
}

func TestLeaderContent(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR____BB______BB
		RR____BB______BB
	`, `
		  <style>
		    @page {
		      size: 16px 2px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: leader(' . ') 'a';
		    }
		  </style>
		  <div>a</div>
	`)
}

func TestLeaderFloat(t *testing.T) {
	t.Skip("not supported: a leader next to a float is not laid out around it")
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		bbGRR___BB____BB
		bbGRR___BB____BB
		GGGRR___BB____BB
		___RR___BB____BB
	`, `
		  <style>
		    @page {
		      size: 16px 4px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    article {
		      background: lime;
		      color: navy;
		      float: left;
		      height: 3px;
		      width: 3px;
		    }
		    div::after {
		      color: blue;
		      content: leader('. ') 'a';
		    }
		  </style>
		  <div>a<article>a</article></div>
		  <div>a</div>
	`)
}

func TestLeaderFloatSmall(t *testing.T) {
	t.Skip("not supported: a leader next to a float is not laid out around it")
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		bbRRBB__BB____BB
		bbRRBB__BB____BB
		RR__BB__BB____BB
		RR__BB__BB____BB
	`, `
		  <style>
		    @page {
		      size: 16px 4px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    article {
		      background: lime;
		      color: navy;
		      float: left;
		    }
		    div::after {
		      color: blue;
		      content: leader('. ') 'a';
		    }
		  </style>
		  <div>a<article>a</article></div>
		  <div>a</div>
	`)
}

func TestLeaderInInline(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR__GGBBBBBB__RR
		RR__GGBBBBBB__RR
	`, `
		  <style>
		    @page {
		      size: 16px 2px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    span {
		      color: lime;
		    }
		    span::after {
		      color: blue;
		      content: leader('-');
		    }
		  </style>
		  <div>a <span>a</span> a</div>
	`)
}

func TestLeaderBadAlignment(t *testing.T) {
	t.Skip("not supported: a leader whose text is wider than its repetitions is not aligned to the line end")
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RRRRRR__________
		RRRRRR__________
		______BB______RR
		______BB______RR
	`, `
		  <style>
		    @page {
		      size: 16px 4px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: leader(' - ') 'a';
		    }
		  </style>
		  <div>aaa</div>
	`)
}

func TestLeaderSimpleRtl(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		BB__BBBBBBBB__RR
		BB__BBBBBBBB__RR
		BBBB__BBBB__RRRR
		BBBB__BBBB__RRRR
		BBBBBB__BBBB__RR
		BBBBBB__BBBB__RR
	`, `
		  <style>
		    @page {
		      size: 16px 6px;
		    }
		    body {
		      color: red;
		      counter-reset: count;
		      direction: rtl;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      /* RTL Mark used in second space */
		      content: ' ' leader(dotted) '\200f ' counter(count, lower-roman);
		      counter-increment: count;
		    }
		  </style>
		  <div>a</div>
		  <div>bb</div>
		  <div>c</div>
	`)
}

func TestLeaderTooLongRtl(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		______RRRRRRRRRR
		______RRRRRRRRRR
		BB__BBBBBBBBBBBB
		BB__BBBBBBBBBBBB
		__RR__RR__RR__RR
		__RR__RR__RR__RR
		______RR__RR__RR
		______RR__RR__RR
		BBBB__BBBBBBBBBB
		BBBB__BBBBBBBBBB
		__RR__RR__RR__RR
		__RR__RR__RR__RR
		BBBBBB__BBBB__RR
		BBBBBB__BBBB__RR
	`, `
		  <style>
		    @page {
		      size: 16px 14px;
		    }
		    body {
		      color: red;
		      counter-reset: count;
		      direction: rtl;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      /* RTL Mark used in second space */
		      content: ' ' leader(dotted) '\200f ' counter(count, lower-roman);
		      counter-increment: count;
		    }
		  </style>
		  <div>aaaaa</div>
		  <div>a a a a a a a</div>
		  <div>a a a a a</div>
	`)
}

func TestLeaderFloatLeader(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR____________BB
		RR____________BB
		RRRR__________BB
		RRRR__________BB
		RR____________BB
		RR____________BB
	`, `
		  <style>
		    @page {
		      size: 16px 6px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: leader(' . ') 'a';
		      float: right;
		    }
		  </style>
		  <div>a</div>
		  <div>bb</div>
		  <div>c</div>
	`)
}

func TestLeaderEmptyString(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RRRR____
		________
	`, `
		  <style>
		    @page {
		      size: 8px 2px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 1px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: leader('');
		    }
		  </style>
		  <div>aaaa</div>
	`)
}

func TestLeaderZeroWidthString(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RRRR____
		________
	`, `
		  <style>
		    @page {
		      size: 8px 2px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 1px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: leader('\200b');  /* zero-width space */
		    }
		  </style>
		  <div>aaaa</div>
	`)
}

func TestLeaderAbsolute(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		BBBBRRRR
		______GG
	`, `
		  <style>
		    @page {
		      size: 8px 2px;
		    }
		    body {
		      color: red;
		      font-family: testfont;
		      font-size: 1px;
		      line-height: 1;
		    }
		    div::before {
		      color: blue;
		      content: leader('z');
		    }
		    article {
		      bottom: 0;
		      color: lime;
		      position: absolute;
		      right: 0;
		    }
		  </style>
		  <div>aa<article>bb</article>aa</div>
	`)
}

func TestLeaderPadding(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR__BBBBBBBB__BB
		RR__BBBBBBBB__BB
		__RR__BBBB__BBBB
		__RR__BBBB__BBBB
	`, `
		  <style>
		    @page {
		      size: 16px 4px;
		    }
		    body {
		      color: red;
		      counter-reset: count;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: ' ' leader(dotted) ' ' counter(count, lower-roman);
		      counter-increment: count;
		    }
		    div + div {
		      padding-left: 2px;
		    }
		  </style>
		  <div>a</div>
		  <div>b</div>
	`)
}

func TestLeaderInlinePadding(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR__BBBBBBBB__BB
		RR__BBBBBBBB__BB
		__RR__BBBB__BBBB
		__RR__BBBB__BBBB
	`, `
		  <style>
		    @page {
		      size: 16px 4px;
		    }
		    body {
		      color: red;
		      counter-reset: count;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    span::after {
		      color: blue;
		      content: ' ' leader(dotted) ' ' counter(count, lower-roman);
		      counter-increment: count;
		    }
		    div + div span {
		      padding-left: 2px;
		    }
		  </style>
		  <div><span>a</span></div>
		  <div><span>b</span></div>
	`)
}

func TestLeaderMargin(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR__BBBBBBBB__BB
		RR__BBBBBBBB__BB
		__RR__BBBB__BBBB
		__RR__BBBB__BBBB
	`, `
		  <style>
		    @page {
		      size: 16px 4px;
		    }
		    body {
		      color: red;
		      counter-reset: count;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    div::after {
		      color: blue;
		      content: ' ' leader(dotted) ' ' counter(count, lower-roman);
		      counter-increment: count;
		    }
		    div + div {
		      margin-left: 2px;
		    }
		  </style>
		  <div>a</div>
		  <div>b</div>
	`)
}

func TestLeaderInlineMargin(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR__BBBBBBBB__BB
		RR__BBBBBBBB__BB
		__RR__BBBB__BBBB
		__RR__BBBB__BBBB
	`, `
		  <style>
		    @page {
		      size: 16px 4px;
		    }
		    body {
		      color: red;
		      counter-reset: count;
		      font-family: testfont;
		      font-size: 2px;
		      line-height: 1;
		    }
		    span::after {
		      color: blue;
		      content: ' ' leader(dotted) ' ' counter(count, lower-roman);
		      counter-increment: count;
		    }
		    div + div span {
		      margin-left: 2px;
		    }
		  </style>
		  <div><span>a</span></div>
		  <div><span>b</span></div>
	`)
}
