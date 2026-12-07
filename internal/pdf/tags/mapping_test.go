package tags

import "testing"

func TestStructureType(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		want string
	}{
		{"div", "Div"},
		{"a", "Link"},
		{"a::before", "Link"},
		{"abbr", "NonStruct"},
		{"span", "Span"},
		{"main", "Part"},
		{"article", "Art"},
		{"section", "Sect"},
		{"blockquote", "BlockQuote"},
		{"p", "P"},
		{"p::before", "NonStruct"},
		{"h1", "H1"},
		{"h6", "H6"},
		{"h7", "NonStruct"},
		{"ul", "L"},
		{"ol", "L"},
		{"dl", "L"},
		{"li", "LI"},
		{"dt", "LI"},
		{"dd", "LI"},
		{"li::marker", "Lbl"},
		{"table", "Table"},
		{"tr", "TR"},
		{"th", "TH"},
		{"td", "TD"},
		{"thead", "THead"},
		{"tbody", "TBody"},
		{"tfoot", "TFoot"},
		{"img", "Figure"},
		{"{http://www.w3.org/2000/svg}svg", "Figure"},
		{"svg", "NonStruct"},
		{"caption", "Caption"},
		{"figcaption", "Caption"},
		{"figure", "NonStruct"},
		{"html", "NonStruct"},
		{"body", "NonStruct"},
	} {
		if got := StructureType(tc.tag, true); got != tc.want {
			t.Errorf("StructureType(%q) = %q, want %q", tc.tag, got, tc.want)
		}
	}
	if got := StructureType("p", false); got != "NonStruct" {
		t.Errorf("StructureType without element = %q, want NonStruct", got)
	}
}
