package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

func TestColumnRuleSolid(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		a_r_a
		a_r_a
		_____
	`, `
      <style>
        img { display: inline-block; width: 1px; height: 1px }
        div { columns: 2; column-rule-style: solid;
              column-rule-width: 1px; column-gap: 3px;
              column-rule-color: red }
        body { margin: 0; font-size: 0 }
        @page { margin: 0; size: 5px 3Px }
      </style>
      <div>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
      </div>`)
}

func TestColumnRuleDotted(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		a_r_a
		a___a
		a_r_a
	`, `
      <style>
        img { display: inline-block; width: 1px; height: 1px }
        div { columns: 2; column-rule-style: dotted;
              column-rule-width: 1px; column-gap: 3px;
              column-rule-color: red }
        body { margin: 0; font-size: 0 }
        @page { margin: 0; size: 5px 3px }
      </style>
      <div>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
      </div>`)
}

func TestColumnRuleSpan(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		___________
		___________
		___________
		___a_______
		___a_r_a___
		___a_r_a___
		___________
		___________
		___________
	`, `
      <style>
        img { display: inline-block; width: 1px; height: 1px }
        div { columns: 2; column-rule: 1px solid red; column-gap: 3px }
        article { column-span: all }
        body { margin: 0; font-size: 0 }
        @page { margin: 3px; size: 11px 9px }
      </style>
      <div>
        <article>
          <img src=blue.jpg>
        </article>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
      </div>`)
}

func TestColumnRuleNormalGap(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		a___a
		a___a
		_____
	`, `
      <style>
        img { display: inline-block; width: 1px; height: 1px }
        div { columns: 2; column-gap: normal }
        body { margin: 0; font: 3px/0 testfont }
        @page { margin: 0; size: 5PX 3px }
      </style>
      <div>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
      </div>`)
}

func TestColumnRuleRTL(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		a_r_a
		a___a
		a_r_a
	`, `
      <style>
        img { display: inline-block; width: 1px; height: 1px }
        div { columns: 2; column-rule-style: dotted;
              column-rule-width: 1px; column-gap: 3px;
              column-rule-color: red; direction: rtl }
        body { margin: 0; font-size: 0 }
        @page { margin: 0; size: 5px 3px }
      </style>
      <div>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
        <img src=blue.jpg>
      </div>`)
}
