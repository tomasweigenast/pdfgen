package cascade_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// The computed value of an axis depends on the specified value of the other
// one (CSS Overflow 3 §3.1).
func TestOverflowAxesComputedValue(t *testing.T) {
	tests := []struct {
		css, x, y string
	}{
		{"", "visible", "visible"},
		{"overflow-x: clip", "clip", "visible"},
		{"overflow-y: clip", "visible", "clip"},
		{"overflow: clip", "clip", "clip"},
		{"overflow: visible", "visible", "visible"},
		{"overflow-x: scroll", "scroll", "auto"},
		{"overflow-y: auto", "auto", "auto"},
		{"overflow: clip auto", "hidden", "auto"},
		{"overflow: auto clip", "auto", "hidden"},
		{"overflow: scroll auto", "scroll", "auto"},
		{"overflow: scroll", "scroll", "scroll"},
		{"overflow: clip hidden", "hidden", "hidden"},
		{"overflow: visible hidden", "auto", "hidden"},
		{"overflow: hidden visible", "hidden", "auto"},
		{"overflow-x: unset; overflow-y: scroll", "auto", "scroll"},
		{"overflow-y: unset; overflow-x: auto", "auto", "auto"},
	}
	for _, tt := range tests {
		style, _ := styled(t, `<style>div { `+tt.css+` }</style><div></div>`)
		s := style("div", 0, "")
		if s.OverflowX() != props.Keyword(tt.x) || s.OverflowY() != props.Keyword(tt.y) {
			t.Errorf("%q: overflow-x %q, overflow-y %q, want %q and %q", tt.css, s.OverflowX(), s.OverflowY(), tt.x, tt.y)
		}
	}
}

// inherit takes the computed value of the parent; the rule is applied again to
// the values of the child.
func TestOverflowAxesInheritReappliesTheRule(t *testing.T) {
	style, _ := styled(t, `<style>
		div { overflow-y: hidden }
		.a { overflow-x: inherit }
		.b { overflow: inherit }
		.e { overflow-x: inherit; overflow-y: visible }
		section { overflow-x: clip }
		.c { overflow-y: inherit }
	</style><div><p class=a></p><p class=b></p><p class=e></p></div><section><p class=c></p></section>`)
	tests := []struct {
		name, x, y string
	}{
		// The parent computes to auto/hidden: the child inherits hidden, which
		// turns its visible y into auto.
		{"a", "auto", "auto"},
		{"b", "auto", "hidden"},
		{"e", "auto", "auto"},
		// The parent computes to clip/visible: both axes stay non-scrollable.
		{"c", "visible", "visible"},
	}
	for i, tt := range tests {
		s := style("p", i, "")
		if s.OverflowX() != props.Keyword(tt.x) || s.OverflowY() != props.Keyword(tt.y) {
			t.Errorf(".%s: overflow-x %q, overflow-y %q, want %q and %q", tt.name, s.OverflowX(), s.OverflowY(), tt.x, tt.y)
		}
	}
}

func TestOverflowAxesUnsetIsInitial(t *testing.T) {
	style, _ := styled(t, `<style>
		div { overflow: hidden }
		.a { overflow: unset }
		.b { overflow-x: unset }
	</style><div><p class=a></p><p class=b></p></div>`)
	for i, name := range []string{"a", "b"} {
		s := style("p", i, "")
		if s.OverflowX() != "visible" || s.OverflowY() != "visible" {
			t.Errorf(".%s: overflow-x %q, overflow-y %q, want visible visible", name, s.OverflowX(), s.OverflowY())
		}
	}
}

// A clip axis neither scrolls nor creates an independent formatting context.
// Next to a scroll axis, visible computes to auto, which clips in paged media,
// so only clip can leave an axis unclipped.
func TestOverflowAxesClipIsNotAScrollContainer(t *testing.T) {
	tests := []struct {
		css          string
		scroll, x, y bool
	}{
		{"overflow: clip visible", false, true, false},
		{"overflow: visible clip", false, false, true},
		{"overflow: clip", false, true, true},
		{"overflow: hidden visible", true, true, true},
		{"overflow: visible auto", true, true, true},
	}
	for _, tt := range tests {
		style, _ := styled(t, `<style>div { `+tt.css+` }</style><div></div>`)
		s := style("div", 0, "")
		if got := s.IsScrollContainer(); got != tt.scroll {
			t.Errorf("%q: IsScrollContainer() = %v, want %v", tt.css, got, tt.scroll)
		}
		if x, y := s.OverflowClips(); x != tt.x || y != tt.y {
			t.Errorf("%q: OverflowClips() = %v, %v, want %v, %v", tt.css, x, y, tt.x, tt.y)
		}
	}
}
