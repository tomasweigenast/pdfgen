package cascade_test

import (
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestComputedOverflow(t *testing.T) {
	tests := []struct {
		css, x, y string
	}{
		{"", "visible", "visible"},
		{"overflow: hidden", "hidden", "hidden"},
		{"overflow: scroll auto", "scroll", "auto"},
		{"overflow: clip", "clip", "clip"},
		{"overflow: visible clip", "visible", "clip"},
		{"overflow: clip visible", "clip", "visible"},
		// Visible becomes auto and clip becomes hidden next to an axis that
		// is neither of them (CSS Overflow 3 §3.1).
		{"overflow-x: hidden", "hidden", "auto"},
		{"overflow-y: hidden", "auto", "hidden"},
		{"overflow-x: hidden; overflow-y: visible", "hidden", "auto"},
		{"overflow: visible hidden", "auto", "hidden"},
		{"overflow: clip scroll", "hidden", "scroll"},
		{"overflow: auto clip", "auto", "hidden"},
		{"overflow: hidden; overflow-y: clip", "hidden", "hidden"},
		{"overflow-x: clip; overflow-y: auto", "hidden", "auto"},
		// The later declaration of an axis wins.
		{"overflow: hidden; overflow-x: visible", "auto", "hidden"},
		{"overflow-x: hidden; overflow: visible", "visible", "visible"},
		// Invalid values are ignored.
		{"overflow: hidden; overflow-y: none", "hidden", "hidden"},
		{"overflow: hidden; overflow: a b c", "hidden", "hidden"},
	}
	for _, tt := range tests {
		style, _ := styled(t, `<style>div { `+tt.css+` }</style><div></div>`)
		s := style("div", 0, "")
		if s.OverflowX() != props.Keyword(tt.x) || s.OverflowY() != props.Keyword(tt.y) {
			t.Errorf("%q: overflow-x %q, overflow-y %q, want %q and %q", tt.css, s.OverflowX(), s.OverflowY(), tt.x, tt.y)
		}
	}
}

func TestOverflowIsNotInherited(t *testing.T) {
	style, _ := styled(t, `<style>div { overflow: hidden }</style><div><p></p></div>`)
	if p := style("p", 0, ""); p.OverflowX() != "visible" || p.OverflowY() != "visible" {
		t.Errorf("p overflow = %q %q", p.OverflowX(), p.OverflowY())
	}
}

func TestOverflowInheritKeyword(t *testing.T) {
	style, _ := styled(t, `<style>div { overflow: clip visible } p { overflow: inherit } b { overflow-x: inherit; overflow-y: scroll }</style>
		<div><p></p><b></b></div>`)
	if p := style("p", 0, ""); p.OverflowX() != "clip" || p.OverflowY() != "visible" {
		t.Errorf("p overflow = %q %q", p.OverflowX(), p.OverflowY())
	}
	if b := style("b", 0, ""); b.OverflowX() != "hidden" || b.OverflowY() != "scroll" {
		t.Errorf("b overflow = %q %q", b.OverflowX(), b.OverflowY())
	}
}

func TestOverflowWithVar(t *testing.T) {
	style, _ := styled(t, `<style>div { --o: hidden; overflow-x: var(--o); overflow-y: visible }
		p { --o: hidden clip; overflow: var(--o) }</style><div></div><p></p>`)
	if d := style("div", 0, ""); d.OverflowX() != "hidden" || d.OverflowY() != "auto" {
		t.Errorf("div overflow = %q %q", d.OverflowX(), d.OverflowY())
	}
	if p := style("p", 0, ""); p.OverflowX() != "hidden" || p.OverflowY() != "hidden" {
		t.Errorf("p overflow = %q %q", p.OverflowX(), p.OverflowY())
	}
}

func TestOverflowOfScrollContainers(t *testing.T) {
	for css, want := range map[string]bool{
		"": false, "overflow: clip": false, "overflow: visible clip": false,
		"overflow: hidden": true, "overflow-x: auto": true, "overflow: clip scroll": true,
	} {
		style, _ := styled(t, `<style>div { `+css+` }</style><div></div>`)
		if got := style("div", 0, "").IsScrollContainer(); got != want {
			t.Errorf("%q: IsScrollContainer() = %v, want %v", css, got, want)
		}
	}
	style, _ := styled(t, `<style>div { overflow: clip visible }</style><div></div>`)
	if x, y := style("div", 0, "").OverflowClips(); !x || y {
		t.Errorf("OverflowClips() = %v, %v, want true, false", x, y)
	}
}

func TestUnsetInheritsInheritedProperties(t *testing.T) {
	style, _ := styled(t, `<style>
		div { color: red; font-size: 20px; width: 50px; margin-top: 7px; letter-spacing: 3px }
		p { color: unset; font-size: unset; width: unset; margin-top: unset; letter-spacing: unset }
	</style><div><p></p></div>`)
	p := style("p", 0, "")
	if got := p.FontSize(); got != 20 {
		t.Errorf("font-size: unset = %v, want the inherited 20", got)
	}
	if got := p.Color(); got.Coordinates[0] != 1 || got.Coordinates[1] != 0 {
		t.Errorf("color: unset = %v, want the inherited red", got)
	}
	if got := p.Width(); !got.IsAuto() {
		t.Errorf("width: unset = %v, want the initial auto", got)
	}
	if got := p.MarginTop(); got != props.Px(0) {
		t.Errorf("margin-top: unset = %v, want the initial 0", got)
	}
	if got := p.LetterSpacing(); got != props.Px(3) {
		t.Errorf("letter-spacing: unset = %v, want the inherited 3px", got)
	}
}

func TestUnsetOverridesEarlierDeclarations(t *testing.T) {
	style, _ := styled(t, `<style>
		div { color: red; background-color: blue }
		p { color: green; background-color: green }
		p { color: unset; background-color: unset }
	</style><div><p></p></div>`)
	p := style("p", 0, "")
	if got := p.Color(); got.Coordinates[0] != 1 {
		t.Errorf("color = %v, want the inherited red", got)
	}
	if got := p.BackgroundColor(); got.Alpha != 0 {
		t.Errorf("background-color = %v, want the transparent initial value", got)
	}
}

func TestUnsetShorthands(t *testing.T) {
	style, _ := styled(t, `<style>
		div { margin: 9px; padding: 8px; overflow: hidden; font-size: 30px; text-decoration: underline red; word-wrap: break-word }
		p { margin: 1px; padding: 2px; overflow: scroll; font-size: 1px; text-decoration: underline; word-wrap: normal }
		p { margin: unset; padding: unset; overflow: unset; font: unset; text-decoration: unset; word-wrap: unset }
	</style><div><p></p></div>`)
	p := style("p", 0, "")
	if got := p.MarginLeft(); got != props.Px(0) {
		t.Errorf("margin: unset gives %v", got)
	}
	if got := p.PaddingTop(); got != props.Px(0) {
		t.Errorf("padding: unset gives %v", got)
	}
	if p.OverflowX() != "visible" || p.OverflowY() != "visible" {
		t.Errorf("overflow: unset gives %q %q", p.OverflowX(), p.OverflowY())
	}
	if got := p.FontSize(); got != 30 {
		t.Errorf("font: unset gives font-size %v, want the inherited 30", got)
	}
	if got := p.OverflowWrap(); got != "break-word" {
		t.Errorf("word-wrap: unset gives %q, want the inherited break-word", got)
	}
}

func TestUnsetOnTheRoot(t *testing.T) {
	style, _ := styled(t, `<style>html { color: unset; font-size: unset; width: unset }</style><p></p>`)
	html := style("html", 0, "")
	if html.FontSize() != 16 || html.Width().IsAuto() == false {
		t.Errorf("font-size %v, width %v", html.FontSize(), html.Width())
	}
}

func TestUnsetFromVar(t *testing.T) {
	style, _ := styled(t, `<style>
		div { color: red; width: 5px }
		p { --u: unset; color: var(--u); width: var(--u) }
	</style><div><p></p></div>`)
	p := style("p", 0, "")
	if got := p.Color(); got.Coordinates[0] != 1 {
		t.Errorf("color: var(unset) = %v, want the inherited red", got)
	}
	if got := p.Width(); !got.IsAuto() {
		t.Errorf("width: var(unset) = %v, want auto", got)
	}
}

func TestUnsetCustomPropertyInherits(t *testing.T) {
	style, _ := styled(t, `<style>
		div { --w: 11px }
		p { --w: 22px }
		b { --w: unset; width: var(--w) }
	</style><div><p><b></b></p></div>`)
	if got := style("b", 0, "").Width(); got != props.Px(22) {
		t.Errorf("width = %v, want the inherited 22px", got)
	}
}

func channels(c props.Color) [3]float64 {
	return [3]float64{c.Coordinates[0], c.Coordinates[1], c.Coordinates[2]}
}

func near(a, b [3]float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1.0/255 {
			return false
		}
	}
	return true
}

func TestColorMixComputed(t *testing.T) {
	style, _ := styled(t, `<style>
		div { color: rgb(0 255 0) }
		.a { background-color: color-mix(in srgb, red, blue) }
		.b { background-color: color-mix(in srgb, currentcolor, blue 75%) }
		.c { color: color-mix(in srgb, currentcolor, blue); background-color: currentcolor }
		.d { border: 1px solid color-mix(in srgb, currentColor 50%, red) }
		.e { box-shadow: 1px 1px color-mix(in srgb, currentcolor, blue 75%) }
		.f { background-color: color-mix(in oklab, red, blue 50%) }
		.g { background-color: color-mix(in lab, red, blue); color: color-mix(in srgb, red, ) }
		.h { color: color-mix(in srgb, red, blue); background-color: color-mix(in srgb, currentcolor, white) }
	</style><div><i class=a></i><i class=b></i><i class=c></i><i class=d></i><i class=e></i><i class=f></i><i class=g></i><i class=h></i></div>`)
	tests := []struct {
		name string
		got  props.Color
		want [3]float64
	}{
		{"srgb", style("i", 0, "").BackgroundColor(), [3]float64{0.5, 0, 0.5}},
		{"currentcolor", style("i", 1, "").BackgroundColor(), [3]float64{0, 0.25, 0.75}},
		// In color itself, currentcolor is the inherited color.
		{"currentcolor in color", style("i", 2, "").Color(), [3]float64{0, 0.5, 0.5}},
		{"background of a mixed color", style("i", 2, "").ResolvedColor(props.PropBackgroundColor), [3]float64{0, 0.5, 0.5}},
		{"border", style("i", 3, "").BorderTopColor(), [3]float64{0.5, 0.5, 0}},
		{"box shadow", style("i", 4, "").BoxShadow()[0].Color, [3]float64{0, 0.25, 0.75}},
		{"oklab", style("i", 5, "").BackgroundColor(), [3]float64{0.550441, 0.325621, 0.636501}},
		{"mixed color used as currentcolor", style("i", 7, "").BackgroundColor(), [3]float64{0.75, 0.5, 0.75}},
	}
	for _, tt := range tests {
		if tt.got.IsCurrentColor() || tt.got.Space != "srgb" || !near(channels(tt.got), tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, tt.got.Color, tt.want)
		}
	}
	// An unsupported space ignores the declaration.
	if got := style("i", 6, "").BackgroundColor(); got.Alpha != 0 {
		t.Errorf("lab: background-color = %v, want the initial transparent", got.Color)
	}
}

func TestColorMixWithCurrentColorFollowsInheritance(t *testing.T) {
	style, _ := styled(t, `<style>
		div { color: red; background-color: color-mix(in srgb, currentcolor, blue) }
		p { color: lime }
	</style><div><p></p></div>`)
	if got := channels(style("div", 0, "").BackgroundColor()); !near(got, [3]float64{0.5, 0, 0.5}) {
		t.Errorf("div background = %v", got)
	}
	// Computed values are inherited as they are: background-color is not.
	if got := channels(style("p", 0, "").Color()); !near(got, [3]float64{0, 1, 0}) {
		t.Errorf("p color = %v", got)
	}
}

func TestColorMixHostileNesting(t *testing.T) {
	deep := "red"
	for range 50 {
		deep = "color-mix(in srgb, " + deep + ", blue)"
	}
	style, _ := styled(t, `<style>div { background-color: `+deep+` }</style><div></div>`)
	if got := style("div", 0, "").BackgroundColor(); got.Alpha != 0 {
		t.Errorf("a mix nested 50 deep is accepted: %v", got.Color)
	}
}
