package svg

import (
	"errors"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/css/selector"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// declaration is a CSS declaration with a lower-case name and a serialized
// value.
type declaration struct {
	name, value string
}

// ruleMatcher finds the declarations of the rules that match an element.
type ruleMatcher struct {
	m selector.Matcher
}

func (r *ruleMatcher) match(el *element) [][]declaration {
	matches := r.m.Match(el)
	out := make([][]declaration, len(matches))
	for i, m := range matches {
		out[i] = m.Payload.([]declaration)
	}
	return out
}

// styleRules holds the rules of the style sheets of a document, split by
// importance.
type styleRules struct {
	normal, important ruleMatcher
}

// errImport is returned for style sheets with an @import rule, which make
// the whole document fail to load.
var errImport = errors.New("@import rules are not supported in SVG style sheets")

// parseDeclarations parses the content of a style attribute or of a rule.
func parseDeclarations[T syntax.Input](input T) (normal, important []declaration) {
	for _, node := range syntax.ParseBlocksContents(input, false, false) {
		d, ok := node.(*syntax.Declaration)
		if !ok || strings.HasPrefix(d.Name, "-") {
			continue
		}
		value := strings.TrimSpace(syntax.Serialize(d.Value))
		if d.Important {
			important = append(important, declaration{d.LowerName, value})
		} else {
			normal = append(normal, declaration{d.LowerName, value})
		}
	}
	return normal, important
}

// stylesheetRules returns the qualified rules of a style sheet. An @import
// rule with a URL is an error.
func stylesheetRules(rules []syntax.Node) ([]*syntax.QualifiedRule, error) {
	var out []*syntax.QualifiedRule
	for _, rule := range rules {
		switch r := rule.(type) {
		case *syntax.AtRule:
			if r.LowerAtKeyword == "import" && r.Content == nil {
				switch syntax.ParseOneComponentValue(r.Prelude, false).(type) {
				case *syntax.StringToken, *syntax.URLToken:
					return nil, errImport
				}
			}
		case *syntax.QualifiedRule:
			out = append(out, r)
		}
	}
	return out, nil
}

// parseStylesheets collects the rules of the style elements of a document.
func parseStylesheets(root *element) (*styleRules, error) {
	rules := &styleRules{}
	var sheets [][]syntax.Node
	root.iter(func(e *element) bool {
		if e.Tag() == "{"+svgNamespace+"}style" && e.Text != "" {
			if t, ok := e.get("type"); !ok || t == "text/css" {
				sheets = append(sheets, syntax.ParseStylesheet(e.Text, true, true))
			}
		}
		return true
	})

	for _, sheet := range sheets {
		qualified, err := stylesheetRules(sheet)
		if err != nil {
			return nil, err
		}
		for _, rule := range qualified {
			normal, important := parseDeclarations(rule.Content)
			selectors, err := selector.Compile(rule.Prelude, nil)
			if err != nil {
				logging.Warnf("Failed to apply CSS rule in SVG rule: %s", err)
				break
			}
			for _, sel := range selectors {
				if sel.PseudoElement != "" || sel.NeverMatches() {
					continue
				}
				if len(normal) > 0 {
					rules.normal.m.Add(sel, normal)
				}
				if len(important) > 0 {
					rules.important.m.Add(sel, important)
				}
			}
		}
	}
	return rules, nil
}
