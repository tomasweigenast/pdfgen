package cascade_test

import (
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// FuzzCascade computes the style of every element and pseudo-element of a
// small document with an arbitrary stylesheet, and checks that reading a
// property twice gives the same value and that lengths are never NaN.
func FuzzCascade(f *testing.F) {
	body := `<div id=a class="x y"><p>one<span>two</span></p><ul><li>i<li>ii</ul><table><tr><td>c</table><a href="#a">l</a></div>`
	f.Add(body, `div{color:red;margin:1em} p::before{content:"a" counter(c)} li{display:list-item}`)
	f.Add(body, `:root{--a:1px;--b:var(--a) var(--a);--c:var(--b) var(--b)} p{width:var(--c,2px);height:var(--missing)} div{--a:var(--a)}`)
	f.Add(body, `@layer a,b;@layer b{p{color:red}}@layer a.b{p{color:blue}} @media print{@supports (display:grid){div{display:grid}}}`)
	f.Add(body, `ul{counter-reset:c 2147483647} li{counter-increment:c 2147483647} li::marker{content:counters(c,".",upper-roman)} @counter-style t{system:additive;additive-symbols:1 x,0 y;pad:99999999 "z"}`)
	f.Add(body, `p{font-size:calc(1em*1e308);margin:calc(1px/0);width:calc(100%*1e999);line-height:nan} span{font:99999999999999999999px/0 a}`)
	f.Add(body, `a::after{content:target-counter(attr(href),page) target-text(attr(href))} @page{@top-left{content:string(x)}}`)
	f.Add(body, `@import "a.css"; @import url(b.css) layer(x) print; @import "c.css" supports(display:flex);`)
	f.Add(body, `div{all:unset} p{all:inherit;color:inherit} span{display:contents;float:left;position:absolute}`)
	f.Fuzz(func(t *testing.T, bodyHTML, css string) {
		if len(bodyHTML)+len(css) > 4096 {
			t.Skip()
		}
		doc, err := html.Parse(strings.NewReader("<!DOCTYPE html><style>"+css+"</style><body>"+bodyHTML), "", "http://x/")
		if err != nil {
			t.Skip()
		}
		env := csstest.Environment()
		env.Fetcher = &mapFetcher{stop: 8, gen: func(string) (string, bool) { return "p{color:red}", true }}
		env.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
		// A document this small is styled in milliseconds, so a long run is
		// a loop without progress; the engine would only report it as a hang
		// without keeping the input.
		failed := make(chan string, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			sf, err := cascade.ComputeAll(doc, cascade.Options{Environment: env, Targets: targets.NewCollector()})
			if err != nil {
				return
			}
			for _, el := range doc.Elements() {
				for _, pseudo := range []string{"", "before", "after", "marker", "first-line", "first-letter"} {
					if style := sf.Get(el, pseudo); style != nil {
						if msg := checkStyle(el, pseudo, style); msg != "" {
							failed <- msg
							return
						}
					}
				}
			}
		}()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatal("styling did not finish in 20s")
		}
		select {
		case msg := <-failed:
			t.Fatal(msg)
		default:
		}
	})
}

func checkStyle(el *html.Element, pseudo string, style interface {
	Get(props.PropID) props.Value
}) string {
	for id := props.PropID(0); int(id) < props.NumProps(); id++ {
		first := style.Get(id)
		second := style.Get(id)
		if a, b := fmt.Sprintf("%#v", first), fmt.Sprintf("%#v", second); a != b {
			return fmt.Sprintf("%s ::%s %s changed between reads: %s then %s", el.LocalName(), pseudo, id.Name(), a, b)
		}
		var d props.Dimension
		switch v := first.(type) {
		case props.Length:
			d = v.Dimension
		case props.Dimension:
			d = v
		case props.Pixels:
			d = props.Dimension{Value: float64(v), Unit: "px"}
		}
		if math.IsNaN(d.Value) {
			return fmt.Sprintf("%s ::%s %s is NaN", el.LocalName(), pseudo, id.Name())
		}
	}
	return ""
}
