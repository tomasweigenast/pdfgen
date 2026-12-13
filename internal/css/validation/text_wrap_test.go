package validation

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestTextWrapLonghands(t *testing.T) {
	for _, v := range []string{"wrap", "nowrap"} {
		assertExpands(t, "text-wrap-mode: "+v, values{"text-wrap-mode": props.Keyword(v)})
	}
	for _, v := range []string{"auto", "balance", "stable", "pretty"} {
		assertExpands(t, "text-wrap-style: "+v, values{"text-wrap-style": props.Keyword(v)})
	}
	for _, css := range []string{
		"text-wrap-mode: balance", "text-wrap-mode: wrap nowrap", "text-wrap-mode: normal",
		"text-wrap-style: nowrap", "text-wrap-style: Balance 1", "text-wrap-style: 3px",
	} {
		assertInvalid(t, css)
	}
}

func TestTextWrapShorthand(t *testing.T) {
	tests := []struct {
		rule string
		want values
	}{
		{"wrap", values{"text-wrap-mode": props.Keyword("wrap")}},
		{"nowrap", values{"text-wrap-mode": props.Keyword("nowrap")}},
		{"balance", values{"text-wrap-style": props.Keyword("balance")}},
		{"pretty", values{"text-wrap-style": props.Keyword("pretty")}},
		{"stable nowrap", values{"text-wrap-mode": props.Keyword("nowrap"), "text-wrap-style": props.Keyword("stable")}},
		{"nowrap balance", values{"text-wrap-mode": props.Keyword("nowrap"), "text-wrap-style": props.Keyword("balance")}},
		{"BALANCE WRAP", values{"text-wrap-mode": props.Keyword("wrap"), "text-wrap-style": props.Keyword("balance")}},
		{"inherit", inherit("text-wrap-mode", "text-wrap-style")},
	}
	for _, tt := range tests {
		assertExpands(t, "text-wrap: "+tt.rule, tt.want)
	}
}

func TestTextWrapShorthandRejectsInvalidValues(t *testing.T) {
	for _, rule := range []string{"wrap nowrap", "balance pretty", "balance balance", "none", "1px", "wrap balance auto", "wrap, balance"} {
		assertExpansionInvalid(t, "text-wrap: "+rule)
	}
}

func TestTextWrapShorthandAcceptsEachLonghandOnce(t *testing.T) {
	tests := []struct {
		rule string
		want values
	}{
		{"wrap auto", values{"text-wrap-mode": props.Keyword("wrap"), "text-wrap-style": props.Keyword("auto")}},
		{"auto nowrap", values{"text-wrap-mode": props.Keyword("nowrap"), "text-wrap-style": props.Keyword("auto")}},
		{"balance wrap", values{"text-wrap-mode": props.Keyword("wrap"), "text-wrap-style": props.Keyword("balance")}},
	}
	for _, tt := range tests {
		assertExpands(t, "text-wrap: "+tt.rule, tt.want)
	}
	assertExpansionInvalid(t, "text-wrap: wrap auto balance")
}

func TestTextWrapPendingValueReachesEveryLonghand(t *testing.T) {
	for _, tt := range []struct {
		css   string
		names []string
	}{
		{"text-wrap: var(--wrap)", []string{"text-wrap-mode", "text-wrap-style"}},
		{"white-space: var(--space)", []string{"white-space", "text-wrap-mode"}},
	} {
		got := preprocess1(t, tt.css)
		if len(got) != len(tt.names) {
			t.Fatalf("%s: got %d declarations, want %d", tt.css, len(got), len(tt.names))
		}
		pending, ok := got[0].Value.(*props.Pending)
		if !ok {
			t.Fatalf("%s: value = %#v, want a pending value", tt.css, got[0].Value)
		}
		for i, d := range got {
			if d.Name != tt.names[i] {
				t.Errorf("%s: declaration %d is %s, want %s", tt.css, i, d.Name, tt.names[i])
			}
			if d.Value != pending {
				t.Errorf("%s: %s does not share the pending value", tt.css, d.Name)
			}
		}
	}
}

func TestWhiteSpaceInitialResetsTextWrapMode(t *testing.T) {
	got := preprocess1(t, "white-space: initial")
	if len(got) != 2 || got[0].Name != "white-space" || got[1].Name != "text-wrap-mode" {
		t.Fatalf("got %#v, want white-space and text-wrap-mode", got)
	}
	for _, d := range got {
		if d.Value != props.Keyword("initial") {
			t.Errorf("%s = %#v, want initial", d.Name, d.Value)
		}
	}
}

func TestWhiteSpaceSetsTextWrapMode(t *testing.T) {
	for ws, mode := range map[string]string{
		"normal": "wrap", "pre-wrap": "wrap", "pre-line": "wrap", "nowrap": "nowrap", "pre": "nowrap",
	} {
		assertExpands(t, "white-space: "+ws, values{"white-space": props.Keyword(ws), "text-wrap-mode": props.Keyword(mode)})
	}
	assertExpands(t, "white-space: inherit", inherit("white-space", "text-wrap-mode"))
	assertExpansionInvalid(t, "white-space: wrap")
	assertExpansionInvalid(t, "white-space: pre nowrap")
}
