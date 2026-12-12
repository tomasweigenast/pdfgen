package cascade_test

import (
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestUnsetResetsNonInheritedShorthands(t *testing.T) {
	style, _ := styled(t, `<style>
		div { border: 3px solid lime; background: blue; border-radius: 5px;
		      outline: 2px dotted lime; column-rule: 4px solid lime; margin: 9px }
		p { border: unset; background: unset; border-radius: unset;
		    outline: unset; column-rule: unset; margin: unset }
	</style><div><p></p></div>`)
	p := style("p", 0, "")
	if p.BorderTopStyle() != "none" || p.BorderTopWidth() != 0 {
		t.Errorf("border: unset gives %q %v", p.BorderTopStyle(), p.BorderTopWidth())
	}
	if c := p.BorderTopColor(); !c.IsCurrentColor() {
		t.Errorf("border-top-color: unset gives %v, want currentcolor", c)
	}
	if c := p.BackgroundColor(); c.Alpha != 0 {
		t.Errorf("background: unset gives %v, want the transparent initial value", c)
	}
	zero := props.LengthPair{X: props.Px(0), Y: props.Px(0)}
	for name, got := range map[string]props.LengthPair{
		"top-left": p.BorderTopLeftRadius(), "top-right": p.BorderTopRightRadius(),
		"bottom-right": p.BorderBottomRightRadius(), "bottom-left": p.BorderBottomLeftRadius(),
	} {
		if got != zero {
			t.Errorf("border-%s-radius: unset gives %v, want %v", name, got, zero)
		}
	}
	if p.OutlineStyle() != "none" || p.ColumnRuleStyle() != "none" {
		t.Errorf("outline and column-rule styles = %q and %q, want none", p.OutlineStyle(), p.ColumnRuleStyle())
	}
	if c := p.OutlineColor(); !c.IsCurrentColor() {
		t.Errorf("outline-color: unset gives %v, want currentcolor", c)
	}
	if p.MarginTop() != props.Px(0) || p.MarginLeft() != props.Px(0) {
		t.Errorf("margin: unset gives %v %v", p.MarginTop(), p.MarginLeft())
	}
}

func TestUnsetInheritsInheritedShorthands(t *testing.T) {
	style, _ := styled(t, `<style>
		div { color: red; font-size: 30px; letter-spacing: 3px; word-spacing: 5px;
		      list-style: square inside; overflow-wrap: break-word }
		p { color: unset; font-size: unset; letter-spacing: unset; word-spacing: unset;
		    list-style: unset; overflow-wrap: unset }
	</style><div><p></p></div>`)
	p := style("p", 0, "")
	if p.FontSize() != 30 || p.LetterSpacing() != props.Px(3) || p.WordSpacing() != 5 {
		t.Errorf("inherited values = %v, %v, %v", p.FontSize(), p.LetterSpacing(), p.WordSpacing())
	}
	if c := p.Color(); c.Coordinates[0] != 1 || c.Coordinates[1] != 0 {
		t.Errorf("color: unset gives %v, want the inherited red", c)
	}
	if typ := p.ListStyleType(); typ.Name != "square" || p.ListStylePosition() != "inside" {
		t.Errorf("list-style: unset gives %v %q, want the inherited square inside", typ, p.ListStylePosition())
	}
	if p.OverflowWrap() != "break-word" {
		t.Errorf("overflow-wrap: unset gives %q", p.OverflowWrap())
	}
}

func TestUnsetResetsDisplay(t *testing.T) {
	style, _ := styled(t, `<style>div { display: block } p { display: unset }</style><div><p></p></div>`)
	p := style("p", 0, "")
	if got := p.Display(); !slices.Equal(got, props.Display{"inline", "flow"}) {
		t.Errorf("display: unset gives %v, want the initial inline flow", got)
	}
}

// unset substituted through var() is resolved after the substitution.
func TestUnsetFromVarFallback(t *testing.T) {
	style, _ := styled(t, `<style>
		div { color: red }
		p { color: var(--missing, unset); width: var(--missing, unset) }
	</style><div><p></p></div>`)
	p := style("p", 0, "")
	if c := p.Color(); c.Coordinates[0] != 1 || c.Coordinates[1] != 0 {
		t.Errorf("color: var(..., unset) gives %v, want the inherited red", c)
	}
	if !p.Width().IsAuto() {
		t.Errorf("width: var(..., unset) gives %v, want auto", p.Width())
	}
}
